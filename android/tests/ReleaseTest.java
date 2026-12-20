package cn.youyuqin.mobile;
import java.security.*;
import java.util.*;
import java.nio.file.*;

public class ReleaseTest {
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 public static void main(String[] args)throws Exception{
  String key=new String(Files.readAllBytes(Paths.get("assets/release.b64")),"US-ASCII").trim();
  KeyPairGenerator generator=KeyPairGenerator.getInstance("RSA");generator.initialize(2048);
  KeyPair pair=generator.generateKeyPair();byte[] message={1,2,3};
  Signature signer=Signature.getInstance("SHA256withRSA");signer.initSign(pair.getPrivate());signer.update(message);
  byte[] sig=signer.sign();
  String test=Base64.getEncoder().encodeToString(pair.getPublic().getEncoded());
  check(ReleasePolicy.trusted(test,message,sig));
  try{check(!ReleasePolicy.trusted(key,message,sig));}catch(SignatureException expected){}
  message[1]=0;check(!ReleasePolicy.trusted(test,message,sig));
  check(!ReleasePolicy.accepts("pc-3.0.0",false,false,true));
  check(!ReleasePolicy.accepts("mobile-3.0.0-test",false,true,false));
  check(ReleasePolicy.accepts("mobile-3.0.0-test",false,true,true));
  check(!ReleasePolicy.accepts("mobile-3.0.0-test",false,false,true));
  check(!ReleasePolicy.accepts("mobile-3.0.0",true,false,false));
  check(ReleasePolicy.accepts("mobile-3.0.0",false,false,true));
  check(ReleasePolicy.newer(14,15,26,34));
  check(!ReleasePolicy.newer(15,15,26,34));
  check(!ReleasePolicy.newer(16,15,26,34));
  check(!ReleasePolicy.newer(14,15,35,34));
  System.out.println("Release signature, platform, channel, downgrade and SDK checks passed");
 }
}
