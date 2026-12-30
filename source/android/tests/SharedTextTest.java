package local.phonebridge;
public final class SharedTextTest {
 public static void main(String[] args){
  SharedText value=new SharedText();
  value.add(null);value.add("");value.add(42);
  if(!value.empty())throw new AssertionError();
  value.add(new StringBuilder("  Привет 👋\n"));
  value.add("B");value.add("B");
  if(!"  Привет 👋\n\nB\nB".equals(value.toString()))throw new AssertionError();
  System.out.println("SharedTextTest OK");
 }
}
