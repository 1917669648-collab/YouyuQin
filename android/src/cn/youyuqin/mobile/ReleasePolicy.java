package cn.youyuqin.mobile;

import java.security.*;
import java.security.spec.X509EncodedKeySpec;
import java.util.Base64;

final class ReleasePolicy {
 static boolean trusted(String publicKey,byte[] data,byte[] signature)throws GeneralSecurityException{
  Signature verifier=Signature.getInstance("SHA256withRSA");
  verifier.initVerify(KeyFactory.getInstance("RSA").generatePublic(new X509EncodedKeySpec(Base64.getDecoder().decode(publicKey))));
  verifier.update(data);
  return verifier.verify(signature);
 }
 static boolean accepts(String tag,boolean draft,boolean pre,boolean test){
  return !draft&&tag.matches("mobile-[0-9]+[.][0-9]+[.][0-9]+(-test)?")&&
     pre==tag.endsWith("-test")&&(!pre||test);
 }
 static boolean newer(int current,int candidate,int min,int sdk){
  return candidate>current&&min>=26&&min<=sdk;
 }
}
