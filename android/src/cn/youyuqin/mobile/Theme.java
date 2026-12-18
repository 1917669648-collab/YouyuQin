package cn.youyuqin.mobile;

import java.util.Map;

// Missing keys are distinct from an explicit selection of Qizhi (jade=false).
final class Theme {
 final boolean jade, sync, hud;
 Theme(Map<String,?> prefs){
  jade=!Boolean.FALSE.equals(prefs.get("jade"));
  sync=!Boolean.FALSE.equals(prefs.get("sync"));
  hud=Boolean.TRUE.equals(prefs.get("hud"));
 }
 boolean overlayJade(){return sync?jade:hud;}
}
