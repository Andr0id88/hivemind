// The same artwork and material treatment as the terminal background.
// Surfaces and engraved-light masks are cached; animation only composites them.
import hubUrl from "../../assets/hive/hub-v2.png";
import workerUrl from "../../assets/hive/worker-v2.png";
import { blackMetal } from "../hive/render";
import { HUB_CROP, NODE_CROP } from "../hive/layout";
import { rgba, type RGB } from "./style";

const load = (src: string) => new Promise<HTMLImageElement>((resolve, reject) => {
  const image = new Image(); image.onload = () => resolve(image); image.onerror = reject; image.src = src;
});

export class MatrixArt {
  private hub: HTMLCanvasElement;
  private worker: HTMLCanvasElement;
  private bands: HTMLCanvasElement[] = [];
  private signal: RGB = [112, 245, 172];
  private stamp = "";
  private constructor(hub: HTMLImageElement, worker: HTMLImageElement) {
    this.hub = blackMetal(hub, 2.25, [[697,181],[1030,329],[1038,527],[697,693],[354,529],[359,326]]);
    this.worker = blackMetal(worker, 2.25, [[634,126],[1028,307],[1038,512],[634,657],[288,511],[294,307]]);
  }
  static async load(): Promise<MatrixArt> { const [h, w] = await Promise.all([load(hubUrl), load(workerUrl)]); return new MatrixArt(h, w); }
  colour(signal: RGB) {
    const key = signal.join(); if (key === this.stamp) return;
    this.signal = signal; this.stamp = key; this.bands = [];
    const source = document.createElement("canvas"); source.width = 380; source.height = 295;
    const S = source.getContext("2d")!; S.drawImage(this.hub, ...HUB_CROP, 0, 0, 380, 295);
    const pixels = S.getImageData(0, 0, 380, 295).data;
    for (let band = 0; band < 5; band++) {
      const c = document.createElement("canvas"); c.width = 380; c.height = 295;
      const C = c.getContext("2d")!, data = C.createImageData(380, 295);
      for (let y = 0; y < 295; y++) for (let x = 0; x < 380; x++) {
        const i = (y * 380 + x) * 4, xx = x - 190, yy = y - 170;
        if (!(Math.abs(xx) < 100 && yy > -145 + Math.abs(xx) * .42 && yy < 4 - Math.abs(xx) * .46)) continue;
        const brightness = Math.max(pixels[i], pixels[i + 1], pixels[i + 2]);
        const radius = Math.hypot((x - 190) / 103.5, (y - 105) / 79);
        data.data[i] = signal[0]; data.data[i + 1] = signal[1]; data.data[i + 2] = signal[2];
        data.data[i + 3] = Math.min(240, Math.max(0, brightness - 92) * 2.1) * Math.exp(-Math.pow((radius - band * .25) / .22, 2));
      }
      C.putImageData(data, 0, 0); this.bands.push(c);
    }
  }
  drawHub(C: CanvasRenderingContext2D, x: number, y: number, scale: number, alpha: number, time: number) {
    const k = 140 * scale / 380;
    C.save(); C.translate(x - 190 * k, y - 148 * k); C.scale(k, k); C.imageSmoothingQuality = "high";
    C.globalAlpha = alpha; C.drawImage(this.hub, ...HUB_CROP, 0, 0, 380, 295);
    C.save(); C.beginPath(); [[190,24],[290,67],[293,127],[190,176],[86,127],[88,67]].forEach(([x,y], i) => i ? C.lineTo(x,y) : C.moveTo(x,y)); C.closePath(); C.clip();
    C.font = "8px monospace"; C.textAlign = "center"; C.fillStyle = rgba(this.signal, 1);
    for (let col = 0; col < 17; col++) {
      const front = (time * .029 + col * 23) % 210;
      for (let row = 0; row < 6; row++) { C.globalAlpha = alpha * (1 - row / 6) * .65; C.fillText((col + row) % 3 ? "0" : "1", 94 + col * 12, front - row * 9); }
    }
    C.restore(); C.globalCompositeOperation = "lighter";
    this.bands.forEach((band, i) => {
      const p = ((time % 3800) / 3800 - i * .052 + 1) % 1;
      const beat = Math.exp(-Math.pow((p - .22) / .09, 2)) + .5 * Math.exp(-Math.pow((p - .46) / .10, 2));
      C.globalAlpha = alpha * Math.min(1, .25 + beat); C.drawImage(band, 0, 0);
    });
    C.restore();
  }
  drawWorker(C: CanvasRenderingContext2D, x: number, y: number, scale: number, alpha: number, time: number, count: number, phase: number) {
    const size = 44 * scale;
    C.save(); C.globalAlpha = alpha; C.imageSmoothingQuality = "high";
    C.drawImage(this.worker, ...NODE_CROP, x - size / 2, y - size * .6, size, size);
    C.translate(x, y - 7 * scale); C.transform(1, -.22, 0, 1, 0, 0);
    C.font = `${7 * scale}px monospace`; C.textAlign = "center"; C.fillStyle = rgba(this.signal, .9); C.fillText(String(count), 0, 0);
    for (let j = 0; j < 5; j++) {
      const lit = (time / 500 + phase + j) % 5 < 1.6;
      C.fillStyle = rgba(this.signal, lit ? .95 : .25);
      C.fillRect((-8 + j * 4) * scale, 4 * scale, 2 * scale, (2 + Math.sin(time / 500 + j + phase) ** 2 * 3) * scale);
    }
    C.restore();
  }
}
