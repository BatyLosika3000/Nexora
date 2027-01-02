package local.phonebridge;

import java.io.*;
import java.security.SecureRandom;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

final class ControlFrame {
 static byte[] exchange(SecretKeySpec key,SecureRandom rng,byte[] json,DataInputStream in,DataOutputStream out)throws Exception{
   return exchangeBounded(key,rng,json,in,out,32768);
 }
 static byte[] exchangeBounded(SecretKeySpec key,SecureRandom rng,byte[] json,DataInputStream in,DataOutputStream out,int maxReply)throws Exception{
   if(json.length>32768-28)throw new IOException("frame size");
   byte[] challenge=new byte[32];in.readFully(challenge);
   byte[] nonce=new byte[12];rng.nextBytes(nonce);
   Cipher enc=Cipher.getInstance("AES/GCM/NoPadding");
   enc.init(Cipher.ENCRYPT_MODE,key,new GCMParameterSpec(128,nonce));
   enc.updateAAD(new byte[]{1});enc.updateAAD(challenge);
   byte[] frame=new byte[16+enc.getOutputSize(json.length)];
   System.arraycopy(nonce,0,frame,4,nonce.length);
   int length=12+enc.doFinal(json,0,json.length,frame,16);
   java.nio.ByteBuffer.wrap(frame).putInt(length);
   out.write(frame,0,length+4);out.flush();
   int size=in.readInt();if(size<28||size>maxReply)throw new IOException();
   byte[] iv=new byte[12],data=new byte[size-12];in.readFully(iv);in.readFully(data);
   Cipher dec=Cipher.getInstance("AES/GCM/NoPadding");
   dec.init(Cipher.DECRYPT_MODE,key,new GCMParameterSpec(128,iv));
   dec.updateAAD(new byte[]{2});dec.updateAAD(challenge);dec.updateAAD(nonce);
   return dec.doFinal(data);
 }
}
