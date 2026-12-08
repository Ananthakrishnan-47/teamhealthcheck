import { ActionItem, ActionItemStatus } from '@/lib/api/action-items';
import { ACTION_ITEM_COLUMNS } from '@/components/actionItemColumns';

/** Same labels the Actions board shows, so the export can't drift from the UI. */
export function actionStatusLabel(status: ActionItemStatus): string {
  return ACTION_ITEM_COLUMNS.find((c) => c.status === status)?.label ?? status;
}

/** One export row per action item. `teamName` is added for multi-team exports. */
export function buildActionItemRows(items: ActionItem[], teamName?: string) {
  return items.map((a) => ({
    ...(teamName !== undefined ? { Team: teamName } : {}),
    Title: a.title,
    Dimension: a.dimensionName || '',
    Status: actionStatusLabel(a.status),
    'Assigned To': a.assigneeName || '',
    'Due Date': a.dueDate ? new Date(a.dueDate).toLocaleDateString() : '',
    Description: a.description || '',
    'Created By': a.createdByName || '',
    'Created At': new Date(a.createdAt).toLocaleDateString(),
  }));
}
