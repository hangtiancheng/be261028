/** Deterministic canvas artwork for the demo storefront. */
function fnv1a(str: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    hash ^= str.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

function xorShift32(seed: number): () => number {
  let state = seed || 1;
  return () => {
    state ^= state << 13;
    state ^= state >>> 17;
    state ^= state << 5;
    state >>>= 0;
    return state / 0x100000000;
  };
}

/** Single-argument memoization (replaces es-toolkit memoize to avoid a new dependency). */
function memoize(fn: (key: string) => string): (key: string) => string {
  const cache = new Map<string, string>();
  return (key: string): string => {
    const hit = cache.get(key);
    if (hit !== undefined) return hit;
    const value = fn(key);
    if (cache.size >= 48) cache.delete(cache.keys().next().value!);
    cache.set(key, value);
    return value;
  };
}

function makeCanvas(
  size: number,
): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  return [canvas, canvas.getContext("2d")!];
}

/**
 * Deterministic user avatar (identicon style, circular clip): the seed (e.g.
 * userId) picks the hue pair and the mirrored 5×5 module pattern.
 */
export const genAvatarArt = memoize((seed: string): string => {
  const SIZE = 128;
  const [canvas, ctx] = makeCanvas(SIZE);
  const rand = xorShift32(fnv1a(`avatar:${seed}`));

  const hue = Math.floor(rand() * 360);
  const hue2 = (hue + 40 + Math.floor(rand() * 80)) % 360;

  ctx.save();
  ctx.beginPath();
  ctx.arc(SIZE / 2, SIZE / 2, SIZE / 2, 0, Math.PI * 2);
  ctx.clip();

  const bg = ctx.createLinearGradient(0, 0, SIZE, SIZE);
  bg.addColorStop(0, `hsl(${hue}, 78%, 62%)`);
  bg.addColorStop(1, `hsl(${hue2}, 72%, 44%)`);
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, SIZE, SIZE);

  // Mirrored identicon modules.
  const GRID = 5;
  const CELL = SIZE / GRID;
  for (let col = 0; col < Math.ceil(GRID / 2); col++) {
    for (let row = 0; row < GRID; row++) {
      if (rand() >= 0.55) continue;
      ctx.fillStyle = `hsla(0, 0%, 100%, ${(0.16 + rand() * 0.3).toFixed(3)})`;
      const pad = CELL * 0.12;
      ctx.fillRect(
        col * CELL + pad,
        row * CELL + pad,
        CELL - pad * 2,
        CELL - pad * 2,
      );
      const mirrorCol = GRID - 1 - col;
      if (mirrorCol !== col) {
        ctx.fillRect(
          mirrorCol * CELL + pad,
          row * CELL + pad,
          CELL - pad * 2,
          CELL - pad * 2,
        );
      }
    }
  }

  // Subtle top-left highlight for depth.
  const sheen = ctx.createRadialGradient(
    SIZE * 0.3,
    SIZE * 0.25,
    0,
    SIZE * 0.3,
    SIZE * 0.25,
    SIZE * 0.75,
  );
  sheen.addColorStop(0, "hsla(0, 0%, 100%, 0.22)");
  sheen.addColorStop(1, "hsla(0, 0%, 100%, 0)");
  ctx.fillStyle = sheen;
  ctx.fillRect(0, 0, SIZE, SIZE);

  ctx.restore();
  return canvas.toDataURL();
});

/**
 * Simulated payment QR code: the seed (e.g. outTradeNo) drives the module
 * distribution; includes the standard QR visual elements (three finder
 * patterns + timing lines + pseudo-random data modules). Not a real QR code.
 */
export const genQrArt = memoize((seed: string): string => {
  const MODULES = 25;
  const QUIET = 2;
  const CELL = 8;
  const SIZE = (MODULES + QUIET * 2) * CELL;
  const [canvas, ctx] = makeCanvas(SIZE);
  const rand = xorShift32(fnv1a(`qr:${seed}`));

  const DARK = "#18181b";
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, SIZE, SIZE);
  ctx.fillStyle = DARK;

  const at = (row: number, col: number): void => {
    ctx.fillRect((QUIET + col) * CELL, (QUIET + row) * CELL, CELL, CELL);
  };
  const inFinder = (row: number, col: number): boolean =>
    (row < 8 && col < 8) ||
    (row < 8 && col >= MODULES - 8) ||
    (row >= MODULES - 8 && col < 8);

  // Data modules.
  for (let row = 0; row < MODULES; row++) {
    for (let col = 0; col < MODULES; col++) {
      if (!inFinder(row, col) && rand() > 0.5) at(row, col);
    }
  }
  // Timing lines (alternating modules on row/column 6).
  for (let i = 8; i < MODULES - 8; i++) {
    if (i % 2 === 0) {
      at(6, i);
      at(i, 6);
    }
  }
  // The three finder patterns.
  const finder = (topRow: number, leftCol: number): void => {
    ctx.fillStyle = DARK;
    ctx.fillRect(
      (QUIET + leftCol) * CELL,
      (QUIET + topRow) * CELL,
      CELL * 7,
      CELL * 7,
    );
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(
      (QUIET + leftCol + 1) * CELL,
      (QUIET + topRow + 1) * CELL,
      CELL * 5,
      CELL * 5,
    );
    ctx.fillStyle = DARK;
    ctx.fillRect(
      (QUIET + leftCol + 2) * CELL,
      (QUIET + topRow + 2) * CELL,
      CELL * 3,
      CELL * 3,
    );
  };
  finder(0, 0);
  finder(0, MODULES - 7);
  finder(MODULES - 7, 0);

  return canvas.toDataURL();
});
