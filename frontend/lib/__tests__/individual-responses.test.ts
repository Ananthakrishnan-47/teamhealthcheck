import { describe, it, expect } from 'vitest';
import { excludePostWorkshop } from '../individual-responses';

describe('excludePostWorkshop', () => {
  it('drops post-workshop sessions and keeps individual ones in order', () => {
    const rows = [
      { sessionId: 'a', surveyType: 'individual' },
      { sessionId: 'b', surveyType: 'post_workshop' },
      { sessionId: 'c', surveyType: 'individual' },
    ];
    expect(excludePostWorkshop(rows).map((r) => r.sessionId)).toEqual(['a', 'c']);
  });

  it('keeps sessions with no surveyType (older rows are individual)', () => {
    const rows: { sessionId: string; surveyType?: string }[] = [{ sessionId: 'a' }];
    expect(excludePostWorkshop(rows)).toHaveLength(1);
  });

  it('returns an empty list when every session is post-workshop', () => {
    expect(excludePostWorkshop([{ surveyType: 'post_workshop' }])).toEqual([]);
  });
});
