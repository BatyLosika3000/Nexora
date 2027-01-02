package local.phonebridge;
import android.graphics.*;
import android.graphics.drawable.Drawable;

// Vector placeholders while the real Windows icon arrives. No bitmap scaling for controls.
final class RemoteSymbol extends Drawable {
  final String type;
  final boolean selected;
  final int accent, muted;
  final Paint p = new Paint(Paint.ANTI_ALIAS_FLAG);
  RemoteSymbol(String type, boolean selected, int accent, int muted) {
    this.type = type;
    this.selected = selected;
    this.accent = accent;
    this.muted = muted;
  }
  public int getIntrinsicWidth() {
    return 48;
  }
  public int getIntrinsicHeight() {
    return 48;
  }
  public void setAlpha(int a) {
    p.setAlpha(a);
  }
  public void setColorFilter(ColorFilter f) {
    p.setColorFilter(f);
  }
  public int getOpacity() {
    return PixelFormat.TRANSLUCENT;
  }
  public void draw(Canvas c) {
    Rect r = getBounds();
    c.save();
    c.translate(r.left, r.top);
    c.scale(r.width() / 32f, r.height() / 32f);
    p.setStyle(Paint.Style.STROKE);
    p.setColor(selected ? accent : muted);
    p.setStrokeWidth(1.9f);
    p.setStrokeCap(Paint.Cap.ROUND);
    switch (type) {
      case "root":
      case "dir":
        p.setStyle(Paint.Style.FILL);
        p.setColor(0xffd69f48);
        c.drawRoundRect(2, 5, 15, 17, 3, 3, p);
        c.drawRoundRect(2, 8, 30, 26, 3, 3, p);
        p.setColor(0xffffd383);
        c.drawRoundRect(2, 11, 30, 27, 3, 3, p);
        break;
      case "file":
      case "edit":
        c.drawRoundRect(6, 3, 26, 29, 4, 4, p);
        c.drawLine(11, 12, 21, 12, p);
        c.drawLine(11, 18, 19, 18, p);
        break;
      case "tab":
      case "link":
        c.drawCircle(16, 16, 12, p);
        c.drawOval(11, 4, 21, 28, p);
        c.drawLine(5, 16, 27, 16, p);
        break;
      case "window":
      case "desktop":
      case "installed":
      case "pin":
        c.drawRoundRect(2, 5, 30, 23, 4, 4, p);
        c.drawLine(16, 23, 16, 27, p);
        c.drawLine(10, 27, 22, 27, p);
        break;
      case "toggle":
      case "option":
      case "tabitem":
        c.drawCircle(16, 16, 11, p);
        if (selected) {
          p.setStyle(Paint.Style.FILL);
          c.drawCircle(16, 16, 7, p);
        }
        break;
      default:
        for (int i = 9; i <= 23; i += 7) c.drawLine(6, i, 26, i, p);
    }
    c.restore();
  }
}
