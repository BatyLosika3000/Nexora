// Nexora Radio: native WinRT adapters. No network sockets, script or process execution.
// C ABI, explicit handles, bounded messages, one MTA worker per radio operation.
#include <winrt/Windows.Foundation.h>
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <winrt/Windows.Foundation.Collections.h>
#include <winrt/Windows.Devices.Bluetooth.h>
#include <winrt/Windows.Devices.Bluetooth.Advertisement.h>
#include <winrt/Windows.Devices.Bluetooth.GenericAttributeProfile.h>
#include <winrt/Windows.Devices.WiFiDirect.h>
#include <winrt/Windows.Security.Credentials.h>
#include <winrt/Windows.Security.Cryptography.h>
#include <winrt/Windows.Storage.Streams.h>
#include <algorithm>
#include <array>
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstdio>
#include <cstring>
#include <deque>
#include <memory>
#include <mutex>
#include <stdexcept>
#include <string>
#include <thread>

using namespace std::chrono_literals;
using namespace winrt;
using namespace Windows::Foundation;
using namespace Windows::Devices::Bluetooth;
using namespace Windows::Devices::Bluetooth::Advertisement;
using namespace Windows::Devices::Bluetooth::GenericAttributeProfile;
using namespace Windows::Devices::WiFiDirect;
using namespace Windows::Security::Credentials;
using namespace Windows::Security::Cryptography;
using namespace Windows::Storage::Streams;

namespace {
enum class Mode : uint32_t { publisher=1, scanner=2, gatt=3 };
struct State {
    std::mutex mutex;
    std::condition_variable cv;
    std::deque<std::string> messages, tickets;
    std::atomic<bool> stop{false};
    bool finished=false; // protected by mutex
    std::atomic<uint64_t> packets{0}, matched{0}, uuids{0};
    void emit(std::string msg) {
        std::lock_guard lock(mutex);
        if (stop || finished) return;
        if(messages.size() >= 128) messages.pop_front();
        messages.push_back(std::move(msg));
        cv.notify_all();
    }
    void request_stop() { std::lock_guard lock(mutex); stop=true; cv.notify_all(); }
    void finish() { std::lock_guard lock(mutex); finished=true; cv.notify_all(); }
    bool pause(std::chrono::milliseconds duration) {
        std::unique_lock lock(mutex);
        cv.wait_for(lock,duration,[&]{return stop.load();});
        return !stop;
    }
    bool next_ticket(std::string& value) {
        std::unique_lock lock(mutex);
        cv.wait(lock,[&]{return stop.load() || !tickets.empty();});
        if(stop) return false;
        value=std::move(tickets.front()); tickets.pop_front(); return true;
    }
};
struct Session {
    Mode mode;
    std::shared_ptr<State> state=std::make_shared<State>();
    std::thread worker;
    explicit Session(Mode value):mode(value){}
    ~Session() {state->request_stop(); if(worker.joinable())worker.join();}
};
struct Cancelled {};
template<class F> struct Finally { F fn; ~Finally(){try{fn();}catch(...){}} };
template<class F> Finally(F)->Finally<F>;
std::string code(uint32_t value) {
    char text[11]; std::snprintf(text,sizeof(text),"0x%08X",value); return text;
}
template<class T> T await(State& state, IAsyncOperation<T> operation) {
    auto expiry=std::chrono::steady_clock::now()+8s;
    while(operation.Status()==AsyncStatus::Started) {
        if(state.stop) {try{operation.Cancel();}catch(...){} throw Cancelled{};}
        if(std::chrono::steady_clock::now()>=expiry) {
            try{operation.Cancel();}catch(...){}
            throw hresult_error(HRESULT_FROM_WIN32(ERROR_TIMEOUT));
        }
        state.pause(50ms);
    }
    if(state.stop) throw Cancelled{};
    return operation.GetResults();
}
void publisher(State& state, std::wstring const& ssid, std::wstring const& key) {
    WiFiDirectAdvertisementPublisher pub;
    Finally cleanup{[&]{pub.Stop();}};
    auto advertisement=pub.Advertisement();
    advertisement.IsAutonomousGroupOwnerEnabled(true);
    auto legacy=advertisement.LegacySettings();
    PasswordCredential credential;
    credential.Password(hstring(key));
    legacy.Ssid(hstring(ssid));
    legacy.Passphrase(credential);
    legacy.IsEnabled(true);
    pub.Start();
    auto expiry=std::chrono::steady_clock::now()+7s;
    bool ready=false;
    while(!state.stop) {
        auto status=pub.Status();
        if(status==WiFiDirectAdvertisementPublisherStatus::Started) {
            if(!ready){state.emit("READY"); ready=true;}
        } else if(status==WiFiDirectAdvertisementPublisherStatus::Aborted ||
                  status==WiFiDirectAdvertisementPublisherStatus::Stopped) {
            if(!ready)state.emit("ERR 80004005");
            return;
        }
        if(!ready && std::chrono::steady_clock::now()>=expiry) {
            state.emit("ERR 800705B4"); return;
        }
        state.pause(ready?1000ms:100ms);
    }
}
std::string uuid_text(guid const& id) {
    char out[33];
    std::snprintf(out,sizeof(out),"%08x%04x%04x%02x%02x%02x%02x%02x%02x%02x%02x",
       unsigned(id.Data1),unsigned(id.Data2),unsigned(id.Data3),
       unsigned(id.Data4[0]),unsigned(id.Data4[1]),unsigned(id.Data4[2]),unsigned(id.Data4[3]),
       unsigned(id.Data4[4]),unsigned(id.Data4[5]),unsigned(id.Data4[6]),unsigned(id.Data4[7]));
    return out;
}
std::string hex_text(std::array<uint8_t,16> const& bytes) {
    static char const digits[]="0123456789abcdef";
    std::string hex;
    for(uint8_t b:bytes){hex+=digits[b>>4];hex+=digits[b&15];}
    return hex;
}
void sample(State& state, BluetoothLEAdvertisementReceivedEventArgs const& args) {
    if(state.stop)return;
    auto advertisement=args.Advertisement();
    if(!advertisement)return;
    ++state.packets;
    auto rssi=std::to_string(args.RawSignalStrengthInDBm());
    auto address=std::to_string(args.BluetoothAddress());
    std::string kind="Unknown";
    try {
        auto type=args.BluetoothAddressType();
        if(type==BluetoothAddressType::Random)kind="Random";
        else if(type==BluetoothAddressType::Public)kind="Public";
    }catch(...){}
    auto report=[&](std::string const& hex){
        ++state.matched;
        state.emit("UUID "+hex+" "+rssi+" "+address+" "+kind);
    };
    for(auto id:advertisement.ServiceUuids()) {
        ++state.uuids;
        auto hex=uuid_text(id);
        if(hex.starts_with("5042")){report(hex);return;}
    }
    for(uint8_t type:{uint8_t(6),uint8_t(7)}) {
        for(auto section:advertisement.GetSectionsByType(type)) {
            auto data=section.Data();
            if(data.Length()<16 || data.Length()%16!=0)continue;
            auto reader=DataReader::FromBuffer(data);
            Finally cleanup{[&]{reader.Close();}};
            while(reader.UnconsumedBufferLength()>=16) {
                std::array<uint8_t,16> bytes{};
                reader.ReadBytes(bytes);
                std::reverse(bytes.begin(),bytes.end());
                if(bytes[0]==80 && bytes[1]==66){report(hex_text(bytes));return;}
            }
        }
    }
    for(auto section:advertisement.GetSectionsByType(255)) {
        auto data=section.Data();
        if(data.Length()!=20)continue;
        auto reader=DataReader::FromBuffer(data);
        Finally cleanup{[&]{reader.Close();}};
        std::array<uint8_t,20> bytes{};
        reader.ReadBytes(bytes);
        if(bytes[0]!=255 || bytes[1]!=255 || bytes[2]!=80 || bytes[3]!=66)continue;
        auto buffer=CryptographicBuffer::CreateFromByteArray(array_view<uint8_t const>(bytes.data()+4,bytes.data()+20));
        auto tag=to_string(CryptographicBuffer::EncodeToBase64String(buffer));
        while(!tag.empty()&&tag.back()=='=')tag.pop_back();
        std::replace(tag.begin(),tag.end(),'+','-');
        std::replace(tag.begin(),tag.end(),'/','_');
        ++state.matched;state.emit("RSSI "+tag+" "+rssi);
    }
}
void scanner(std::shared_ptr<State> const& state) {
    BluetoothLEAdvertisementWatcher watcher;
    watcher.ScanningMode(BluetoothLEScanningMode::Active);
    std::weak_ptr<State> weak=state;
    auto token=watcher.Received([weak](auto const&, BluetoothLEAdvertisementReceivedEventArgs const& args){
        if(auto locked=weak.lock())try{sample(*locked,args);}catch(...){}
    });
    Finally cleanup{[&]{try{watcher.Stop();}catch(...){} watcher.Received(token);}};
    watcher.Start();
    state->emit("READY");
    auto next=std::chrono::steady_clock::now();
    while(!state->stop) {
        auto status=watcher.Status();
        if(status!=BluetoothLEAdvertisementWatcherStatus::Started && status!=BluetoothLEAdvertisementWatcherStatus::Created) {
            state->emit("ERROR watcher "+std::to_string(static_cast<int>(status)));return;
        }
        if(std::chrono::steady_clock::now()>=next) {
            state->emit("COUNT "+std::to_string(state->packets.load())+" "+std::to_string(state->matched.load())+" "+std::to_string(state->uuids.load()));
            next=std::chrono::steady_clock::now()+3s;
        }
        state->pause(500ms);
    }
}
std::string status_text(GattCommunicationStatus status) {
    switch(status){
        case GattCommunicationStatus::Success:return "Success";
        case GattCommunicationStatus::Unreachable:return "Unreachable";
        case GattCommunicationStatus::ProtocolError:return "ProtocolError";
        case GattCommunicationStatus::AccessDenied:return "AccessDenied";
        default:return "Error";
    }
}
constexpr guid service_id{0x63de1b89,0xe09b,0x47b4,{0x9f,0x06,0x84,0x2a,0xa8,0xc1,0x66,0xad}};
constexpr guid channel_id{0x7216fb42,0x171c,0x4efa,{0xbb,0x02,0xb2,0x66,0x4a,0x8f,0x84,0xd1}};
constexpr guid data_id{0x2a49e885,0xc3eb,0x4ca3,{0x90,0xac,0xe9,0x7d,0x67,0x71,0xe6,0xc1}};
void gatt(std::shared_ptr<State> shared,std::wstring const& addr,std::wstring const& kind) {
    State& state=*shared;
    std::weak_ptr<State> weak=shared;
    GattCharacteristic data{nullptr};
    event_token onData{},onStatus{};
    std::string stage="address";
    BluetoothLEDevice device{nullptr};
    GattDeviceService service{nullptr};
    GattSession session{nullptr};
    Finally cleanup{[&]{
        if(data&&onData.value){try{data.ValueChanged(onData);}catch(...){}}
        if(device&&onStatus.value){try{device.ConnectionStatusChanged(onStatus);}catch(...){}}
        if(session){try{session.MaintainConnection(false);}catch(...){}}
        if(service){try{service.Close();}catch(...){}}
        if(device){try{device.Close();}catch(...){}}
    }};
    auto fail=[&](std::string const& detail,uint32_t hr=0x80004005){state.emit("FAIL "+stage+" "+detail+" "+code(hr));};
    try {
        size_t used=0;uint64_t address=std::stoull(addr,&used,10);
        if(used!=addr.size() || address==0 || address>0xffffffffffffULL){fail("InvalidAddress");return;}
        if(kind==L"Public" || kind==L"Random") {
            device=await(state,BluetoothLEDevice::FromBluetoothAddressAsync(address,kind==L"Public"?BluetoothAddressType::Public:BluetoothAddressType::Random));
        }else device=await(state,BluetoothLEDevice::FromBluetoothAddressAsync(address));
        if(!device){fail("NoDevice");return;}
        stage="service";
        auto services=await(state,device.GetGattServicesForUuidAsync(service_id,BluetoothCacheMode::Uncached));
        if(services.Status()!=GattCommunicationStatus::Success){fail(status_text(services.Status()));return;}
        if(services.Services().Size()==0){fail("NotFound");return;}
        service=services.Services().GetAt(0);
        stage="channel";
        auto channels=await(state,service.GetCharacteristicsForUuidAsync(channel_id,BluetoothCacheMode::Uncached));
        if(channels.Status()!=GattCommunicationStatus::Success){fail(status_text(channels.Status()));return;}
        GattCharacteristic characteristic{nullptr};
        for(auto item:channels.Characteristics())if(item.Uuid()==channel_id){characteristic=item;break;}
        if(!characteristic){fail("NotFound");return;}
        stage="session";
        try{session=service.Session();if(session&&session.CanMaintainConnection())session.MaintainConnection(true);}catch(...){}
        std::string ticket;
        while(state.next_ticket(ticket)) {
            if(ticket=="SUB"){
                // Only requested after the paired Android peer confirms the wake ticket.
                stage="subscribe";
                try{
                    auto found=await(state,service.GetCharacteristicsForUuidAsync(data_id,BluetoothCacheMode::Uncached));
                    if(found.Status()!=GattCommunicationStatus::Success || !found.Characteristics().Size()){state.emit("LEGACY"); continue;}
                    data=found.Characteristics().GetAt(0);
                    onData=data.ValueChanged([weak](GattCharacteristic const&,GattValueChangedEventArgs const& args) noexcept {
                        try{ if(auto p=weak.lock()){
                            auto bytes=args.CharacteristicValue();
                            if(bytes.Length()>=3 && bytes.Length()<=512)
                                p->emit("RX "+to_string(CryptographicBuffer::EncodeToBase64String(bytes)));
                        }}catch(...){}
                    });
                    auto sub=await(state,data.WriteClientCharacteristicConfigurationDescriptorAsync(GattClientCharacteristicConfigurationDescriptorValue::Indicate));
                    if(sub!=GattCommunicationStatus::Success){state.emit("LEGACY");continue;}
                    onStatus=device.ConnectionStatusChanged([weak](BluetoothLEDevice const& dev,auto const&) noexcept {
                        try{if(dev.ConnectionStatus()==BluetoothConnectionStatus::Disconnected)
                            if(auto p=weak.lock())p->request_stop();}catch(...){}
                    });
                    state.emit("PIPE");
                }catch(Cancelled const&){throw;}catch(...){state.emit("LEGACY");}
                continue;
            }
            if(ticket.size()>1 && ticket[0]=='D' && (ticket.size()!=24)){
                stage="data";
                if(!data){fail("NoData");return;}
                auto payload=CryptographicBuffer::DecodeFromBase64String(to_hstring(ticket.substr(1)));
                auto reader=DataReader::FromBuffer(payload);
                auto pdu=session?session.MaxPduSize():23;
                uint32_t step=std::min(180,std::max(18,int(pdu)-5));
                for(uint32_t seq=0;reader.UnconsumedBufferLength();seq++){
                    if(state.stop)return;
                    auto size=std::min(step,reader.UnconsumedBufferLength());
                    DataWriter writer;
                    writer.ByteOrder(ByteOrder::BigEndian);
                    writer.WriteUInt16(uint16_t(seq | (size==reader.UnconsumedBufferLength()?0x8000:0)));
                    writer.WriteBuffer(reader.ReadBuffer(size));
                    auto sent=await(state,data.WriteValueWithResultAsync(writer.DetachBuffer(),GattWriteOption::WriteWithResponse));
                    if(sent.Status()!=GattCommunicationStatus::Success){fail("Write");return;}
                }
                continue;
            }
            stage="input";
            if(ticket.size()!=24){fail("InvalidLength");return;}
            auto buffer=CryptographicBuffer::DecodeFromBase64String(to_hstring(ticket));
            if(buffer.Length()!=16 || to_string(CryptographicBuffer::EncodeToBase64String(buffer))!=ticket){fail("InvalidTicket");return;}
            stage="write";
            auto result=await(state,characteristic.WriteValueWithResultAsync(buffer,GattWriteOption::WriteWithResponse));
            if(result.Status()!=GattCommunicationStatus::Success){
                auto detail=status_text(result.Status());
                if(auto protocol=result.ProtocolError()) {
                    char extra[8];std::snprintf(extra,sizeof(extra),"-ATT%02X",unsigned(protocol.Value()));detail+=extra;
                }
                fail(detail);return;
            }
            state.emit("OK");
        }
    }catch(Cancelled const&){}catch(hresult_error const& e){fail("WinRT",static_cast<uint32_t>(e.code().value));}
    catch(...){fail("Error");}
}
void worker(std::shared_ptr<State> state,Mode mode,std::wstring a,std::wstring b) noexcept {
    Finally end{[&]{state->finish();}};
    try{
        init_apartment(apartment_type::multi_threaded);
        Finally uninit{[]{uninit_apartment();}};
        if(mode==Mode::publisher)publisher(*state,a,b);
        else if(mode==Mode::scanner)scanner(state);
        else gatt(state,a,b);
    }catch(Cancelled const&){}catch(hresult_error const& e){
        auto hr=code(static_cast<uint32_t>(e.code().value));
        if(mode==Mode::publisher)state->emit("ERR "+hr.substr(2));
        else if(mode==Mode::scanner)state->emit("ERROR WinRT "+hr);
        else state->emit("FAIL init WinRT "+hr);
    }catch(...){
        if(mode==Mode::publisher)state->emit("ERR 80004005");
        else if(mode==Mode::scanner)state->emit("ERROR WinRT");
        else state->emit("FAIL init Error 0x80004005");
    }
}
} // namespace

#define RADIO_API extern "C" __declspec(dllexport)
RADIO_API uint32_t PB_RadioVersion() noexcept {return 1;}
RADIO_API void* PB_RadioOpen(uint32_t mode,wchar_t const* a,wchar_t const* b,uint32_t* error) noexcept {
    if(error)*error=0;
    try{
        if(mode<1||mode>3||!a||!b){if(error)*error=ERROR_INVALID_PARAMETER;return nullptr;}
        std::wstring first(a),second(b);
        if(first.size()>64||second.size()>64){if(error)*error=ERROR_INVALID_PARAMETER;return nullptr;}
        if(mode==1 && (first.empty()||first.size()>32||second.size()<8||second.size()>63)){if(error)*error=ERROR_INVALID_PARAMETER;return nullptr;}
        auto handle=std::make_unique<Session>(static_cast<Mode>(mode));
        handle->worker=std::thread(worker,handle->state,handle->mode,std::move(first),std::move(second));
        return handle.release();
    }catch(...){if(error)*error=ERROR_GEN_FAILURE;return nullptr;}
}
RADIO_API int32_t PB_RadioRead(void* handle,char* buffer,uint32_t capacity,uint32_t timeout) noexcept {
    try{
        if(!handle||!buffer||capacity<2||capacity>4096)return -2;
        auto& state=*static_cast<Session*>(handle)->state;
        std::unique_lock lock(state.mutex);
        state.cv.wait_for(lock,std::chrono::milliseconds(std::min(timeout,1000u)),[&]{return state.stop||state.finished||!state.messages.empty();});
        if(state.stop)return -1;
        if(state.messages.empty())return state.finished?-1:0;
        auto const& value=state.messages.front();
        if(value.size()>=capacity)return -2;
        std::memcpy(buffer,value.data(),value.size());buffer[value.size()]='\0';
        int32_t n=static_cast<int32_t>(value.size());state.messages.pop_front();return n;
    }catch(...){return -2;}
}
RADIO_API int32_t PB_RadioWrite(void* handle,char const* ticket,uint32_t length) noexcept {
    try {
        if(!handle||!ticket||length<3||length>43705)return -2;
        if(length!=24 && !(length==3&&!std::memcmp(ticket,"SUB",3)) && ticket[0]!='D')return -2;
        auto* session=static_cast<Session*>(handle);
        if(session->mode!=Mode::gatt)return -2;
        auto& state=*session->state;
        std::lock_guard lock(state.mutex);
        if(state.stop||state.finished||state.tickets.size()>=8)return -1;
        state.tickets.emplace_back(ticket,length);state.cv.notify_all();return 1;
    }catch(...){return -2;}
}
RADIO_API void PB_RadioStop(void* handle) noexcept {if(handle)static_cast<Session*>(handle)->state->request_stop();}
RADIO_API void PB_RadioClose(void* handle) noexcept {delete static_cast<Session*>(handle);}
