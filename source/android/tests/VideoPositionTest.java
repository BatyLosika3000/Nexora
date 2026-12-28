package local.phonebridge;
public final class VideoPositionTest {
 public static void main(String[] args) {
  Object[] invalid={null,"42",-1,604801,2.5,Double.NaN,Double.POSITIVE_INFINITY,new Object()};
  for(Object n:invalid)if(VideoPosition.parse(n)!=-1)throw new AssertionError("invalid");
  if(VideoPosition.parse(0)!=0||VideoPosition.parse(604800L)!=604800)throw new AssertionError("bounds");
  if(!"01:27".equals(VideoPosition.format(87))||!"1:01:03".equals(VideoPosition.format(3663))||!"00:00".equals(VideoPosition.format(0))||!"".equals(VideoPosition.format(-1)))throw new AssertionError("format");
  System.out.println("Video metadata validation and time formatting OK");
 }
}
