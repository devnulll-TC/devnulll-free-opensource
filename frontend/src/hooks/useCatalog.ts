import { useState, useEffect, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { api, errMessage } from '../lib/api';
import type { Block } from '../lib/types';
import { localizeBlock } from '../lib/catalogLabels';
import { useToast } from './useToast';

// useCatalog loads the block catalog once for the palette / property editor.
// The catalog comes from Go in English; in dev (lng === 'ru') we overlay the
// Russian labels here so every consumer (palette, property panel, flow nodes)
// gets localized blocks from a single point and reacts to language changes.
export function useCatalog() {
  const { flash } = useToast();
  const { i18n } = useTranslation();
  const [raw, setRaw] = useState<Block[]>([]);

  useEffect(() => {
    api.getCatalog().then(setRaw).catch((e) => flash(errMessage(e)));
  }, [flash]);

  // Normalize fields to an array: blocks with no fields arrive from Go as
  // `fields: null` (nil slice), which would crash any consumer that maps/reads
  // .length (and localizeBlock on RU). Guard once here for every consumer.
  const catalog = useMemo(
    () => raw.map((b) => {
      const lb = localizeBlock(b, i18n.language);
      return lb.fields ? lb : { ...lb, fields: [] };
    }),
    [raw, i18n.language],
  );

  return { catalog };
}
