package local.phonebridge;
public final class PaletteTest{
 public static void main(String[] args){
  if(!"Smoke".equals(new Palette("unknown").name))throw new AssertionError("default");
  if(Palette.NAMES.length!=9)throw new AssertionError("presets");
  for(String name:Palette.NAMES){
   Palette p=new Palette(name);
   if(Palette.contrast(p.ink,p.surface)<4.5||Palette.contrast(p.muted,p.raised)<4.5||Palette.contrast(p.accent,p.surface)<4.5||Palette.contrast(p.onAccent,p.accent)<4.5)
    throw new AssertionError(name+" contrast "+Palette.contrast(p.ink,p.surface)+" "+Palette.contrast(p.muted,p.raised)+" "+Palette.contrast(p.accent,p.surface));
   if(p.light!=("Pearl".equals(name)||"Frost".equals(name)))throw new AssertionError(name+" mode");
  }
  System.out.println("9 palettes: contrast and light/dark mode OK");
 }
}
