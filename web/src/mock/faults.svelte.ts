export type Fault = 'none' | 'notes' | 'replace' | 'restart';
export const faults = $state<{ next: Fault }>({ next: 'none' });

export function consumeNoteFailure() {
  if (faults.next !== 'notes') return false;
  faults.next = 'none';
  return true;
}

export function consumePlanetFailure() {
  const next = faults.next;
  if (next !== 'replace' && next !== 'restart') return null;
  faults.next = 'none';
  return next;
}
