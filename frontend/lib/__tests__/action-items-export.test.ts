import { describe, it, expect } from 'vitest';
import type { ActionItem, ActionItemStatus } from '@/lib/api/action-items';
import { actionStatusLabel, buildActionItemRows } from '../action-items-export';

const item = (id: string, status: ActionItemStatus): ActionItem => ({
  id,
  teamId: 't1',
  dimensionId: null,
  dimensionName: null,
  createdBy: 'u1',
  createdByName: 'Lead',
  assignedTo: null,
  assigneeName: null,
  title: `item ${id}`,
  description: '',
  status,
  dueDate: null,
  assessmentPeriod: null,
  createdAt: '2026-01-15T00:00:00Z',
  updatedAt: '2026-01-15T00:00:00Z',
});

describe('action items export', () => {
  it('labels every status the board has, including On Hold', () => {
    expect(actionStatusLabel('open')).toBe('Open');
    expect(actionStatusLabel('on_hold')).toBe('On Hold');
    expect(actionStatusLabel('in_progress')).toBe('In Progress');
    expect(actionStatusLabel('done')).toBe('Done');
  });

  it('exports each item with its own status, not collapsed to Open', () => {
    const items = [item('1', 'open'), item('2', 'on_hold'), item('3', 'in_progress'), item('4', 'done')];
    expect(buildActionItemRows(items).map((r) => r.Status)).toEqual([
      'Open', 'On Hold', 'In Progress', 'Done',
    ]);
  });

  it('adds a Team column only when a team name is given', () => {
    expect(buildActionItemRows([item('1', 'open')])[0]).not.toHaveProperty('Team');
    expect(buildActionItemRows([item('1', 'open')], 'Falcons')[0]).toHaveProperty('Team', 'Falcons');
  });
});
