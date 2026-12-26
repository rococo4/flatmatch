import { useEffect, useState } from 'react';

/**
 * Подсвечивает незаполненное: после первой попытки сохранить показывает, чего не
 * хватает, и прокручивает к первому такому полю. Заполнил — подсветка гаснет.
 */
export function useRequired(missing: string[]) {
  const [tries, setTries] = useState(0);
  useEffect(() => {
    if (tries) document.querySelector('.wrong')?.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }, [tries]);
  const left = tries ? missing : [];
  return {
    left,
    wrong: (field: string) => left.includes(field),
    ready: () => { setTries((n) => n + 1); return missing.length === 0; },
  };
}
