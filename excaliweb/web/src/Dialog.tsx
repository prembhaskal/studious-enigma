import { useCallback, useEffect, useRef, useState } from "react";

export interface DialogButton {
  label: string;
  value: string;
  kind?: "primary" | "danger";
}

export interface DialogSpec {
  title: string;
  message?: string;
  input?: { initial: string; placeholder?: string };
  buttons: DialogButton[]; // last button is the default (Enter); value "cancel" is Escape
}

export interface DialogResult {
  value: string;
  text: string;
}

type Pending = DialogSpec & { resolve: (r: DialogResult) => void };

/** Promise-based modal dialogs (window.confirm can't offer three choices). */
export function useDialog() {
  const [pending, setPending] = useState<Pending | null>(null);

  const ask = useCallback(
    (spec: DialogSpec) => new Promise<DialogResult>((resolve) => setPending({ ...spec, resolve })),
    [],
  );

  const view = pending ? (
    <DialogView
      spec={pending}
      onDone={(r) => {
        setPending(null);
        pending.resolve(r);
      }}
    />
  ) : null;

  return { ask, view };
}

function DialogView({ spec, onDone }: { spec: DialogSpec; onDone: (r: DialogResult) => void }) {
  const [text, setText] = useState(spec.input?.initial ?? "");
  const inputRef = useRef<HTMLInputElement>(null);
  const defaultButton = spec.buttons[spec.buttons.length - 1];

  useEffect(() => {
    inputRef.current?.select();
  }, []);

  const onKeyDown = (e: React.KeyboardEvent) => {
    e.stopPropagation(); // keep Excalidraw shortcuts out of the dialog
    if (e.key === "Escape") onDone({ value: "cancel", text });
    if (e.key === "Enter") onDone({ value: defaultButton.value, text });
  };

  return (
    <div className="dialog-backdrop" onKeyDown={onKeyDown}>
      <div className="dialog" role="dialog" aria-modal="true" tabIndex={-1} ref={(el) => !spec.input && el?.focus()}>
        <h2>{spec.title}</h2>
        {spec.message && <p>{spec.message}</p>}
        {spec.input && (
          <input
            ref={inputRef}
            value={text}
            placeholder={spec.input.placeholder}
            onChange={(e) => setText(e.target.value)}
            autoFocus
          />
        )}
        <div className="dialog-buttons">
          {spec.buttons.map((b) => (
            <button key={b.value} className={b.kind ?? ""} onClick={() => onDone({ value: b.value, text })}>
              {b.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
