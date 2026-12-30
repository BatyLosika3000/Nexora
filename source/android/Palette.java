package local.phonebridge;

// Desktop theme values, with opaque surfaces appropriate for Android screens.
final class Palette {
 static final String[] NAMES={"Smoke","MD3","Obsidian","Frost","Crystal","Ink","Pearl","Adaptive","Mono","Orbit","Mist","Dusk","Iris","Air","Graphite","Adwaita","Nord","Latte","Tokyo Night","Aurora"};
 private static final int[][] COLORS={
  {0x242a34,0xaac7e8,0xf5f7fa},{0x29263c,0xc3b3ff,0xf6f1ff},
  {0x101218,0xc3d1e8,0xf6f7fa},{0xf0f6fc,0x245d88,0x152638},
  {0x14283f,0x9bd5ff,0xf5f9ff},{0x151b38,0xa6c8ff,0xf5f7ff},
  {0xf7f0e5,0x705238,0x332a23},{0x273c35,0xc1ebd2,0xf3fffa},
  {0x151515,0xeeeeee,0xf5f5f5},
  {0x10151e,0x72d6ff,0xf6f8fc},{0x172929,0x89ebc9,0xf6f8fc},
  {0x2b2032,0xffbf91,0xf6f8fc},{0x21203a,0xc4b8ff,0xf6f8fc},
  {0xf4f6fb,0x075eba,0x161b24},{0x181818,0xe2e2e2,0xfafafa},
  {0x202124,0x83baff,0xf8f8fa},{0x2e3440,0x88c0d0,0xeceff4},
  {0xeff1f5,0x6631b3,0x353649},{0x1a1b26,0x91b3ff,0xd7e0ff},
  {0x122126,0x78edc8,0xf0fffb}
 };
 final String name;
 final boolean light;
 final int surface,accent,ink,base,raised,field,muted,selected,outline,success,error,onAccent;
 Palette(String requested){
  int i=0;
  for(int k=0;k<NAMES.length;k++)if(NAMES[k].equals(requested)){i=k;break;}
  name=NAMES[i];surface=opaque(COLORS[i][0]);accent=opaque(COLORS[i][1]);ink=opaque(COLORS[i][2]);
  light=luminance(surface)>.45;
  base=mix(surface,ink,.025);
  raised=i==1?0xff37334b:mix(surface,ink,.09);
  field=mix(surface,ink,.065);
  muted=i==1?0xffc5bdd9:mix(ink,surface,light?.20:.25);
  selected=mix(surface,accent,.24);
  outline=mix(surface,ink,.19);
  success=light?0xff166c43:0xff8ce3bb;
  error=light?0xff9c3030:0xffffb4ab;
  onAccent=contrast(accent,surface)>=4.5?surface:(luminance(accent)>.18?0xff101218:0xffffffff);
 }
 static int opaque(int c){return c|0xff000000;}
 static int mix(int a,int b,double t){
  int v=0xff000000;
  for(int k=0;k<24;k+=8)v|=(int)Math.round(((a>>k)&255)*(1-t)+((b>>k)&255)*t)<<k;
  return v;
 }
 static double channel(int c){double v=c/255.0;return v<=.04045?v/12.92:Math.pow((v+.055)/1.055,2.4);}
 static double luminance(int c){return .2126*channel((c>>16)&255)+.7152*channel((c>>8)&255)+.0722*channel(c&255);}
 static double contrast(int a,int b){double x=luminance(a),y=luminance(b);return (Math.max(x,y)+.05)/(Math.min(x,y)+.05);}
}
