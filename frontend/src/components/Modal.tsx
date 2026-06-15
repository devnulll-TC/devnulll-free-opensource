import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

// Modal is a single controlled dialog: an optional input (prompt) plus confirm/cancel.
export interface ModalSpec {
  title: string;
  label?: string;       // present => input prompt
  initial?: string;
  placeholder?: string;
  confirmText?: string;
  danger?: boolean;
  onConfirm: (value: string) => void;
}

export function Modal({ spec, onClose }: { spec: ModalSpec | null; onClose: () => void }) {
  const { t } = useTranslation();
  const [value, setValue] = useState('');

  useEffect(() => {
    setValue(spec?.initial ?? '');
  }, [spec]);

  if (!spec) return null;

  const submit = () => {
    if (spec.label && value.trim() === '') return;
    spec.onConfirm(value.trim());
    onClose();
  };

  return (
    <div className="modal-backdrop" onMouseDown={onClose}>
      <div className="modal" onMouseDown={(e) => e.stopPropagation()}>
        <h1>{spec.title}</h1>
        {spec.label && (
          <div className="field">
            <label>{spec.label}</label>
            <input
              type="text"
              autoFocus
              value={value}
              placeholder={spec.placeholder}
              onChange={(e) => setValue(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') submit();
                if (e.key === 'Escape') onClose();
              }}
            />
          </div>
        )}
        <div className="row" style={{ marginTop: 6 }}>
          <span className="spacer" />
          <button className="btn btn-ghost btn-sm" onClick={onClose}>{t('common.cancel')}</button>
          <button
            className="btn btn-primary btn-sm"
            style={spec.danger ? { background: 'var(--danger)' } : undefined}
            onClick={submit}
          >
            {spec.confirmText ?? 'OK'}
          </button>
        </div>
      </div>
    </div>
  );
}
