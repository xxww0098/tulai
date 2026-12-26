import type { ImageEditStateDTO } from "@/mygo";
import { useState } from "react";
import {
  FlipHorizontal2,
  FlipVertical2,
  LockKeyhole,
  LockKeyholeOpen,
  RotateCcw,
  RotateCw,
} from "lucide-react";
import { ImageEdit, invokeIpc } from "@/lib/ipc";
import {
  Adjustment,
  Colors,
  editRefresh,
  Field,
  Segment,
  Toggle,
  type PanelProps,
} from "./BatchControls";

export interface GeometryView {
  previewGeometry: boolean;
  setPreviewGeometry: (v: boolean) => void;
}

export function Geometry({
  st,
  tools,
  change,
  setField,
  previewGeometry,
  setPreviewGeometry,
}: PanelProps & GeometryView) {
  const [ratioTab, setRatioTab] = useState(!!st.cropRatio);
  const [locked, setLocked] = useState(false);
  const [lockRatio, setLockRatio] = useState(1);
  const [rw, rh] = (st.cropRatio || "").split(":");
  const width = ratioTab ? rw || "" : st.dimW;
  const height = ratioTab ? rh || "" : st.dimH;
  const [pendingRatio, setPendingRatio] = useState<[string, string] | null>(null);
  const tab = (ratioTab ? st.ratioTab : st.dimTab) || 0;
  const sizes = tab ? st.mySizes : st.sizePresets;
  const ratios = tab ? st.myRatios.map((ratio) => ({ ratio, label: ratio })) : st.ratioPresets;
  function updateSide(side: 0 | 1, v: string) {
    setPreviewGeometry(false);
    if (ratioTab) {
      const pair: [string, string] = pendingRatio ? [...pendingRatio] : [width, height];
      pair[side] = v;
      setPendingRatio(pair);
      if (+pair[0] && +pair[1]) {
        void invokeIpc(() => ImageEdit.editApplyDims("crop", 0, 0, pair.join(":")), editRefresh);
        setPendingRatio(null);
      }
    } else if (locked && +v) {
      const w = side === 0 ? +v : Math.max(1, Math.round(+v * lockRatio));
      const h = side === 1 ? +v : Math.max(1, Math.round(+v / lockRatio));
      void invokeIpc(() => ImageEdit.editApplyDims(st.mode, w, h, ""), editRefresh);
    } else setField(side === 0 ? "dimW" : "dimH", v || "0");
  }
  return (
    <>
      <Segment
        values={["尺寸", "比例"]}
        selected={+ratioTab}
        onChange={(i) => {
          setPendingRatio(null);
          setRatioTab(!!i);
        }}
      />
      <Segment
        variant="tabs"
        values={["推荐", "我的"]}
        selected={tab}
        onChange={(i) => setField(ratioTab ? "ratioTab" : "dimTab", String(i))}
      />
      <div className="batch-presets tnum" data-testid="edit-size-preset-select">
        {ratioTab
          ? ratios.map(({ ratio, label }, i) => (
              <button
                key={i}
                aria-pressed={st.cropRatio === ratio}
                onClick={() => {
                  setPendingRatio(null);
                  setPreviewGeometry(false);
                  void invokeIpc(() => ImageEdit.editPickRatio(ratio), editRefresh);
                }}
              >
                <span>{label || ratio}</span>
                {label !== ratio && <small>{ratio}</small>}
              </button>
            ))
          : sizes.map(({ label, w, h }, i) => (
              <button
                key={i}
                aria-pressed={+width === w && +height === h}
                onClick={() => {
                  setPreviewGeometry(false);
                  void invokeIpc(
                    () => ImageEdit.editApplyDims(st.mode, Math.max(0, w), Math.max(0, h), ""),
                    editRefresh,
                  );
                }}
              >
                <span>{label?.split(" ")[0] || "自定义"}</span>
                {w > 0 && (
                  <small>
                    {w} × {h}
                  </small>
                )}
              </button>
            ))}
        {!(ratioTab ? ratios : sizes).length && (
          <p className="batch-hint">还没有保存的{ratioTab ? "比例" : "尺寸"}</p>
        )}
      </div>
      <div className="batch-row">
        <Field
          id={ratioTab ? "ratioW" : "dimW"}
          value={pendingRatio?.[0] ?? width}
          label={ratioTab ? "宽度比例" : "宽度"}
          placeholder="宽"
          numeric
          maxLength={5}
          onCommit={(v) => updateSide(0, v)}
        />
        {ratioTab ? (
          <span>∶</span>
        ) : (
          <button
            className="batch-icon"
            title={locked ? "解除比例锁定" : "锁定宽高比"}
            onClick={() => {
              setLockRatio((+width && +height ? +width / +height : st.srcW / st.srcH) || 1);
              setLocked(!locked);
            }}
          >
            {locked ? <LockKeyhole /> : <LockKeyholeOpen />}
          </button>
        )}
        <Field
          id={ratioTab ? "ratioH" : "dimH"}
          value={pendingRatio?.[1] ?? height}
          label={ratioTab ? "高度比例" : "高度"}
          placeholder="高"
          numeric
          maxLength={5}
          onCommit={(v) => updateSide(1, v)}
        />
        {!ratioTab && <span className="shrink-0">像素</span>}
      </div>
      <button
        className="batch-btn"
        onClick={() =>
          void invokeIpc(
            () => (ratioTab ? ImageEdit.editSaveMyRatio() : ImageEdit.editSaveMySize()),
            editRefresh,
          )
        }
      >
        存为我的{ratioTab ? "比例" : "尺寸"}
      </button>
      {!ratioTab && (
        <>
          <div className="batch-label">修改方式</div>
          <div className="batch-types">
            {[
              ["crop", "裁剪"],
              ["pad", "纯色背景"],
              ["stretch", "拉伸"],
              ["fit", "等比缩放"],
            ].map(([key, label]) => (
              <button
                key={key}
                aria-pressed={st.mode === key}
                onClick={() => {
                  setPreviewGeometry(false);
                  setField("mode", key);
                }}
              >
                {label}
              </button>
            ))}
          </div>
          {st.mode === "pad" && (
            <Colors
              transparent
              value={tools.padColor}
              onChange={(padColor) => change((t) => ({ ...t, padColor }))}
            />
          )}
        </>
      )}
      {st.mode === "crop" && (
        <>
          <Segment
            values={["调整裁剪区域", "预览效果"]}
            selected={+previewGeometry}
            onChange={(i) => setPreviewGeometry(!!i)}
          />
          <Toggle
            label="裁剪同一位置"
            checked={st.uniformCrop}
            onChange={(on) => setField("uniformCrop", String(on))}
          />
          {(st.cropBox || st.customCropCount > 0) && (
            <div className="batch-crop-sync" data-testid="edit-crop-sync-box">
              {st.cropBox && (
                <div className="batch-row">
                  <button
                    className="batch-link"
                    disabled={!st.pickedCount}
                    onClick={() => void invokeIpc(() => ImageEdit.editSyncCropTo("picked"), editRefresh)}
                  >
                    同步到已选
                  </button>
                  <button
                    className="batch-link"
                    onClick={() => void invokeIpc(() => ImageEdit.editSyncCropTo("all"), editRefresh)}
                  >
                    同步到全部
                  </button>
                </div>
              )}
              {st.customCropCount > 0 && (
                <div className="batch-row">
                  <span className="tnum">单图裁剪 {st.customCropCount} 张</span>
                  {(["selected", "picked", "all"] as const).map((scope, i) => (
                    <button
                      key={scope}
                      title={["清除当前单图裁剪", "清除已选单图裁剪", "恢复统一裁剪"][i]}
                      className="batch-link"
                      disabled={scope === "picked" && !st.pickedCount}
                      onClick={() =>
                        void invokeIpc(() => ImageEdit.editClearCustomCrops(scope), editRefresh)
                      }
                    >
                      {["当前", "已选", "全部"][i]}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}
        </>
      )}
      <div className="batch-row batch-rotate">
        {(
          [
            ["rotateLeft", "逆时针旋转", RotateCcw],
            ["rotateRight", "顺时针旋转", RotateCw],
            ["flipH", "水平翻转", FlipHorizontal2],
            ["flipV", "垂直翻转", FlipVertical2],
          ] as const
        ).map(([field, title, Glyph]) => (
          <button
            className="batch-btn"
            key={field}
            title={title}
            aria-label={title}
            aria-pressed={field === "flipH" ? st.flipH : field === "flipV" ? st.flipV : undefined}
            onClick={() => {
              setPreviewGeometry(true);
              setField(field, "1");
            }}
          >
            <Glyph size={17} />
          </button>
        ))}
      </div>
    </>
  );
}

export function Compression({ st, tools, change, setField }: PanelProps) {
  const [mode, setMode] = useState(tools.compress || "limit");
  const [unit, setUnit] = useState(tools.targetKb && tools.targetKb % 1024 === 0 ? 1024 : 1);
  const [size, setSize] = useState(String((tools.targetKb ?? 200) / unit));
  const kb = Math.round(Number(size) * unit);
  return (
    <>
      {(
        [
          ["limit", "指定大小"],
          ["small", "缩小优先"],
          ["clear", "清晰度优先"],
        ] as const
      ).map(([id, label]) => (
        <div key={id}>
          <label className="batch-radio">
            <input type="radio" name="compression" checked={mode === id} onChange={() => setMode(id)} />
            {label}
          </label>
          {id !== "limit" && (
            <p className="batch-hint pl-5">
              {id === "small" ? "优先减小文件，适合预览和分享。" : "优先保留细节，适合继续编辑。"}
            </p>
          )}
          {id === "limit" && mode === id && (
            <div className="batch-row mt-2">
              <span className="shrink-0">每张均小于</span>
              <input
                className="batch-input tnum"
                type="number"
                min="1"
                max={524288 / unit}
                value={size}
                aria-label="压缩目标"
                onChange={(e) => setSize(e.currentTarget.value)}
              />
              <select
                className="batch-select"
                aria-label="文件大小单位"
                value={unit}
                onChange={(e) => setUnit(+e.currentTarget.value)}
              >
                <option value={1}>KB</option>
                <option value={1024}>MB</option>
              </select>
            </div>
          )}
        </div>
      ))}
      <button
        className="batch-btn primary"
        disabled={mode === "limit" && (!Number.isFinite(kb) || kb < 1 || kb > 524288)}
        onClick={() => change((t) => ({ ...t, compress: mode, targetKb: mode === "limit" ? kb : 0 }))}
      >
        确认
      </button>
      <p className="batch-hint">指定大小会在需要时降低画质或缩小尺寸。</p>
      <Adjustment
        label="编码品质"
        field="quality"
        min={1}
        reset={92}
        value={+st.quality || 92}
        onChange={(n) => setField("quality", String(n))}
      />
    </>
  );
}

export function Conversion({
  st,
  setField,
  onPdf,
}: {
  st: ImageEditStateDTO;
  setField: PanelProps["setField"];
  onPdf: () => void;
}) {
  const [doc, setDoc] = useState(["pdf", "docx", "xlsx"].includes(st.format));
  const formats = doc
    ? [
        ["docx", "转Word"],
        ["xlsx", "转Excel"],
        ["pdf", "转PDF"],
        ["import", "PDF转图片"],
      ]
    : [
        ["png", "转PNG"],
        ["jpg", "转JPG"],
        ["bmp", "转BMP"],
        ["webp", "转WEBP"],
        ["avif", "转AVIF"],
        ["original", "原格式"],
      ];
  return (
    <>
      <Segment values={["图片", "文档"]} selected={+doc} onChange={(i) => setDoc(!!i)} />
      <div className="batch-formats" data-testid="edit-format-select">
        {formats.map(([key, label]) => (
          <button
            key={key}
            aria-pressed={(st.format === "jpeg" ? "jpg" : st.format || "original") === key}
            onClick={() => (key === "import" ? onPdf() : setField("format", key))}
          >
            <span className={"batch-format-icon fmt-" + key}>
              {key === "original"
                ? "原图"
                : key === "import"
                  ? "IMG"
                  : key.replace(/x$/, "").toUpperCase()}
            </span>
            {label}
          </button>
        ))}
      </div>
      {doc && (
        <p className="batch-hint">
          每张图片保存为独立文档。Word 和 Excel 保留图片，系统支持文字识别时会附上可编辑文字。
        </p>
      )}
    </>
  );
}

export function Rename({ tools, change }: PanelProps) {
  const [prefix, setPrefix] = useState(tools.prefix ?? "");
  const [sequence, setSequence] = useState(
    String(tools.rename ? tools.start || 0 : 1).padStart(tools.digits || 1, "0"),
  );
  const valid = /^\d{1,12}$/.test(sequence) && +sequence <= 999999999 && !/[\\/:*?"<>|]/.test(prefix);
  return (
    <>
      <label>
        名称前缀
        <input
          className="batch-input mt-2"
          value={prefix}
          onChange={(e) => setPrefix(e.currentTarget.value)}
          placeholder="请输入名称前缀"
        />
      </label>
      <label>
        起始序列号
        <input
          className="batch-input tnum mt-2"
          value={sequence}
          inputMode="numeric"
          maxLength={12}
          onChange={(e) => setSequence(e.currentTarget.value.replace(/\D/g, ""))}
        />
      </label>
      <div className="batch-hint tnum truncate">
        {valid
          ? "示例　" +
            prefix +
            sequence +
            "、" +
            prefix +
            String(+sequence + 1).padStart(sequence.length, "0")
          : "请检查文件名和序列号"}
      </div>
      <button
        className="batch-btn primary"
        disabled={!valid}
        onClick={() =>
          change((t) => ({ ...t, rename: true, prefix, start: +sequence, digits: sequence.length }))
        }
      >
        确认
      </button>
    </>
  );
}
