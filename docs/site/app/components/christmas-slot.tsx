import { useEffect, useState } from 'react';
import type { Lang } from '@/lib/i18n';

type Scene = typeof import('./christmas-train');

/** Reserve the train's height during prerender. Load the artwork only for visitors using the theme. */
export function ChristmasSlot({ part, lang }: { part: 'train' | 'ornaments'; lang: Lang }) {
  const [scene, setScene] = useState<Scene>();
  useEffect(() => {
    if (!document.documentElement.hasAttribute('data-christmas')) return;
    let mounted = true;
    import('./christmas-train').then((module) => {
      if (mounted) setScene(module);
    }).catch(() => {});
    return () => { mounted = false; };
  }, []);

  if (part === 'ornaments') return scene ? <scene.ChristmasOrnaments /> : null;
  return scene ? <scene.ChristmasTrain lang={lang} /> : <div className="christmas-rail" aria-hidden="true" />;
}
