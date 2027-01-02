#include "../uia_policy.h"
#include <cassert>
#include <iostream>
using namespace nexora_visual;
int main(){
 assert(!editor(false,true,false,false,true,false,L"document"));
 assert(!editor(false,false,true,false,true,false,L"group"));
 assert(editor(false,true,false,true,true,true,L"document"));
 assert(editor(false,false,false,false,true,false,L"textbox"));
 assert(editor(true,false,false,false,false,false,L""));
 assert(editor(false,false,true,true,false,false,L""));
 assert(!editor(false,false,true,false,true,false,L"link"));
 assert(controlRole(L"menuitemradio")&&controlRole(L"option")&&controlRole(L"tab"));
 assert(!legacyEditable(0x20000000UL)&&!legacyEditable(0x40)&&!legacyEditable(1)&&legacyEditable(0));
 std::cout<<"UIA container, edit, legacy and protected-state policy passed\n";
}
