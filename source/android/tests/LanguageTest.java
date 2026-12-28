package local.phonebridge;
public final class LanguageTest {
 public static void main(String[] args) {
  if(!Lang.translate("Настройки",true).equals("Settings"))throw new AssertionError();
  if(!Lang.translate("Настройки",false).equals("Настройки"))throw new AssertionError();
  if(!Lang.translate("Передача завершена",true).equals("Transfer complete"))throw new AssertionError();
  if(!Lang.translate("user text",true).equals("user text"))throw new AssertionError();
  System.out.println("LanguageTest OK");
 }
}
