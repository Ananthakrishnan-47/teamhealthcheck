import { describe, it, expect } from 'vitest';
import { getRoleBadgeColor, getRoleLabel } from '../role-badge';

const LEVELS = [
  { id: 'a', name: 'Senior VP' },
  { id: 'b', name: 'Director' },
  { id: 'c', name: 'Engineering Manager' },
  { id: 'd', name: 'Team Lead' },
  { id: 'e', name: 'Team Member' },
];

describe('role badge', () => {
  it('maps a role to the Users tab colors by the level name', () => {
    expect(getRoleBadgeColor(LEVELS, 'a')).toBe('bg-purple-100 text-purple-700');
    expect(getRoleBadgeColor(LEVELS, 'b')).toBe('bg-blue-100 text-blue-700');
    expect(getRoleBadgeColor(LEVELS, 'c')).toBe('bg-green-100 text-green-700');
    expect(getRoleBadgeColor(LEVELS, 'd')).toBe('bg-yellow-100 text-yellow-700');
    expect(getRoleBadgeColor(LEVELS, 'e')).toBe('bg-gray-100 text-gray-700');
  });

  it('uses gray for a level it does not know', () => {
    expect(getRoleBadgeColor(LEVELS, 'zzz')).toBe('bg-gray-100 text-gray-700');
    expect(getRoleBadgeColor([], 'a')).toBe('bg-gray-100 text-gray-700');
  });

  it('labels with the level name, or the raw id when unknown', () => {
    expect(getRoleLabel(LEVELS, 'd')).toBe('Team Lead');
    expect(getRoleLabel(LEVELS, 'zzz')).toBe('zzz');
  });
});
