/**
 * @file QrCode.tsx
 * @description A QR code drawn in the browser as one SVG path (qrcode-generator, MIT, no dependencies). The text never leaves the page: a device password's QR needs the password, which the server only sends once. Black on white with the four-module quiet zone, in both themes: a phone camera does not read an inverted code reliably.
 * Used by: Settings, Other devices.
 */
import { useMemo } from 'react';
import qrcode from 'qrcode-generator';

const QUIET = 4;

export function QrCode({ text, label, size = 176 }: { text: string; label: string; size?: number }) {
  const { count, path } = useMemo(() => {
    const qr = qrcode(0, 'M');
    qr.addData(text);
    qr.make();
    const n = qr.getModuleCount();
    let d = '';
    for (let row = 0; row < n; row += 1) for (let col = 0; col < n; col += 1) if (qr.isDark(row, col)) d += `M${col + QUIET} ${row + QUIET}h1v1h-1z`;
    return { count: n, path: d };
  }, [text]);
  const side = count + QUIET * 2;
  return (
    <svg role="img" aria-label={label} viewBox={`0 0 ${side} ${side}`} width={size} height={size} shapeRendering="crispEdges" data-testid="qr-code" className="rounded-xl">
      <rect width={side} height={side} fill="white" />
      <path d={path} fill="black" />
    </svg>
  );
}
