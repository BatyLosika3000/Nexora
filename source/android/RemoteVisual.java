package local.phonebridge;

// 34dp is the largest real shortcut glyph in RemoteApps. Cache buckets let
// different density phones request a native asset without an upscaled raster.
final class RemoteVisual {
  static int iconEdge(float density) {
    int need = (int)Math.ceil(34d * density);
    for (int n : new int[]{40, 48, 64, 80, 96, 128}) if (need <= n) return n;
    return 160;
  }
  static boolean iconDimensions(int w, int h) { return w > 0 && h > 0 && w <= 160 && h <= 160; }
  private RemoteVisual() {}
}
