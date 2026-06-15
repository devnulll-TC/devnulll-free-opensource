// i18n bootstrap (react-i18next). English is the canonical language and the only
// one shipped to users in production. Russian is a dev-only convenience toggled
// from the titlebar (see components/Titlebar). In production lng is forced to
// 'en' regardless of any stored preference.
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import { en } from './locales/en';
import { ru } from './locales/ru';

const LANG_KEY = 'lang';

// initialLang: prod is always English; dev reads the stored preference.
const initialLang = import.meta.env.DEV ? localStorage.getItem(LANG_KEY) || 'en' : 'en';

i18n.use(initReactI18next).init({
  resources: {
    en: { translation: en },
    ru: { translation: ru },
  },
  lng: initialLang,
  fallbackLng: 'en',
  interpolation: { escapeValue: false }, // React already escapes
});

// setLang switches the UI language and persists the choice (dev only — the
// production build never renders the toggle that calls this).
export function setLang(lang: string) {
  localStorage.setItem(LANG_KEY, lang);
  i18n.changeLanguage(lang);
}

export default i18n;
