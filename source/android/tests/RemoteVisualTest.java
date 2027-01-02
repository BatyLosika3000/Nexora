package local.phonebridge;
public final class RemoteVisualTest {
  public static void main(String[] args) {
    // Includes Redmi Note 10S's common xxhdpi class and a very high-density display.
    float[] densities = {.75f,1f,1.5f,2f,2.625f,3f,3.5f,4f,6f};
    for(float d: densities) {
      int n=RemoteVisual.iconEdge(d);
      if (n < Math.min(160, Math.ceil(34*d)) || n > 160 || !RemoteVisual.iconDimensions(n,n))
        throw new AssertionError("density "+d+", source "+n);
    }
    if (RemoteVisual.iconDimensions(0,40) || RemoteVisual.iconDimensions(900,900)
        || RemoteVisual.iconDimensions(40,161) || !RemoteVisual.iconDimensions(40,40))
      throw new AssertionError("bounds");
    System.out.println("Remote Apps: density-aware shortcuts and icon decode bounds OK");
  }
}
