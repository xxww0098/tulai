import type { EditAssetDTO } from "@/mygo";
import { ImageEdit } from "@/lib/ipc";

// These are only called inside invokeIpc, as part of a user paste or file pick.
export async function pasteImages(files: File[]): Promise<EditAssetDTO[]> {
  const assets: EditAssetDTO[] = [];
  for (const file of files) {
    if (file.size > 48 * 1024 * 1024) throw new Error("粘贴图片过大，请通过打开图片导入");
    const encoded = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onerror = () => reject(reader.error);
      reader.onload = () => resolve(String(reader.result).split(",")[1]);
      reader.readAsDataURL(file);
    });
    assets.push(await ImageEdit.editImportImage("粘贴图片", encoded));
  }
  return assets;
}

export async function openPdf(
  file: File,
  signal: AbortSignal,
  progress: (i: number, total: number) => void,
) {
  const [pdf, worker] = await Promise.all([
    import("pdfjs-dist/legacy/build/pdf.mjs"),
    import("pdfjs-dist/legacy/build/pdf.worker.min.mjs?url"),
  ]);
  pdf.GlobalWorkerOptions.workerSrc = worker.default;
  const task = pdf.getDocument({
    data: new Uint8Array(await file.arrayBuffer()),
    useWasm: false,
    useWorkerFetch: false,
    maxImageSize: 64 * 1024 * 1024,
    useSystemFonts: true,
  });
  const paths: string[] = [];
  const canvas = document.createElement("canvas");
  try {
    const doc = await task.promise;
    for (let pageNumber = 1; pageNumber <= Math.min(5000, doc.numPages); pageNumber++) {
      if (signal.aborted) break;
      progress(pageNumber, doc.numPages);
      const page = await doc.getPage(pageNumber);
      const { width, height } = page.getViewport({ scale: 1 });
      const scale = Math.min(
        2,
        Math.sqrt(12_000_000 / (width * height)),
        8192 / Math.max(width, height),
      );
      const viewport = page.getViewport({ scale });
      canvas.width = Math.ceil(viewport.width);
      canvas.height = Math.ceil(viewport.height);
      await page.render({ canvas, viewport }).promise;
      if (signal.aborted) break;
      const name = file.name.replace(/\.pdf$/i, "") + "_" + String(pageNumber).padStart(3, "0");
      const written = await ImageEdit.editImportImage(name, canvas.toDataURL("image/png").split(",")[1]);
      paths.push(written.path);
      page.cleanup();
      if (paths.length === 10) {
        await ImageEdit.editAddPaths(paths.splice(0));
      }
    }
  } finally {
    canvas.width = canvas.height = 1;
    await task.destroy();
    if (paths.length) await ImageEdit.editAddPaths(paths);
  }
}
