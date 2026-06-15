import CodeMirror from '@uiw/react-codemirror';
import { javascript } from '@codemirror/lang-javascript';
import { useTranslation } from 'react-i18next';

// CodeField is the JS editor for code-blocks (goja runtime: read/write `vars`,
// read-only `user`, `return true/false` → ok/error).
export function CodeField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { t } = useTranslation();
  return (
    <div className="code-field">
      <CodeMirror
        value={value ?? ''}
        height="180px"
        extensions={[javascript()]}
        onChange={onChange}
        basicSetup={{ lineNumbers: true, foldGutter: false, highlightActiveLine: false }}
      />
      <div className="field-help">{t('code.helpAvailable')} <code>vars</code> {t('code.helpReadWrite')} <code>user</code> {t('code.helpRead')} <code>return true/false</code> {t('code.helpBranch')}</div>
    </div>
  );
}
