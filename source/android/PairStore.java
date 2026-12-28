package local.phonebridge;

import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

// Keep the existing wire protocol; protect the pairing record at rest.
// Cache only in process memory, never log or export the pairing secret.
final class PairStore {
 private static final String ALIAS="nexora_pair_v1", RECORD="pair_cipher_v1", LEGACY="btPair";
 private static final byte[] AAD="local.phonebridge/pair/v1".getBytes(StandardCharsets.UTF_8);
 private static volatile String current="";
 private static volatile boolean failed;
 static String get(){return current;}
 static boolean has(){return !current.isEmpty();}
 static boolean failed(){return failed;}
 static boolean lan(){return current.startsWith("PBL1|");}
 static boolean valid(String value){String[] p=value.split("[|]",-1);return value.matches("PBB2[|](?i:[0-9a-f]{2}(:[0-9a-f]{2}){5})[|][A-Za-z0-9_-]{43}")||(p.length==3&&p[0].equals("PBL1")&&LanLink.privateIP(p[1])&&p[2].matches("[A-Za-z0-9_-]{43}"));}
 private static KeyStore store()throws Exception{
  KeyStore ks=KeyStore.getInstance("AndroidKeyStore");ks.load(null);return ks;
 }
 private static SecretKey key(boolean create)throws Exception{
  KeyStore ks=store();
  if(ks.containsAlias(ALIAS))return (SecretKey)ks.getKey(ALIAS,null);
  if(!create)throw new java.security.GeneralSecurityException("missing key");
  KeyGenerator kg=KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES,"AndroidKeyStore");
  kg.init(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_ENCRYPT|KeyProperties.PURPOSE_DECRYPT)
    .setKeySize(256).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
    .setRandomizedEncryptionRequired(true).build());
  return kg.generateKey();
 }
 static synchronized void init(SharedPreferences p){
  current="";failed=false;
  try{
   if(p.contains(RECORD)){
    String[] parts=p.getString(RECORD,"").split(":",-1);
    if(parts.length!=2)throw new java.security.GeneralSecurityException("record");
    byte[] iv=Base64.decode(parts[0],Base64.NO_WRAP), encrypted=Base64.decode(parts[1],Base64.NO_WRAP);
    if(iv.length!=12||encrypted.length>256)throw new java.security.GeneralSecurityException("record");
    Cipher c=Cipher.getInstance("AES/GCM/NoPadding");
    c.init(Cipher.DECRYPT_MODE,key(false),new GCMParameterSpec(128,iv));c.updateAAD(AAD);
    String value=new String(c.doFinal(encrypted),StandardCharsets.UTF_8);
    if(!valid(value))throw new java.security.GeneralSecurityException("record");
    if(p.contains(LEGACY)&&!p.edit().remove(LEGACY).commit())throw new java.io.IOException("storage");
    current=value;
   }else if(p.contains(LEGACY)){
    // One atomic preference update: encrypted record plus removal of plaintext.
    save(p,p.getString(LEGACY,""));
   }
  }catch(Exception e){current="";failed=true;}
 }
 static synchronized void save(SharedPreferences p,String value)throws Exception{
  if(!valid(value))throw new java.security.GeneralSecurityException("pair");
  Cipher c=Cipher.getInstance("AES/GCM/NoPadding");
  c.init(Cipher.ENCRYPT_MODE,key(true));c.updateAAD(AAD);
  byte[] encrypted=c.doFinal(value.getBytes(StandardCharsets.UTF_8));
  String record=Base64.encodeToString(c.getIV(),Base64.NO_WRAP)+":"+Base64.encodeToString(encrypted,Base64.NO_WRAP);
  if(!p.edit().putString(RECORD,record).remove(LEGACY).commit())throw new java.io.IOException("storage");
  current=value;failed=false;
 }
 static synchronized boolean forget(SharedPreferences p){
  current="";failed=false;
  boolean removed=p.edit().remove(RECORD).remove(LEGACY).commit();
  try{store().deleteEntry(ALIAS);}catch(Exception e){failed=true;return false;}
  failed=!removed;return removed;
 }
}
