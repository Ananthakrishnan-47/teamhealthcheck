import type { HierarchyLevel } from '@/lib/api/admin';

type LevelRef = Pick<HierarchyLevel, 'id' | 'name'>;

const FALLBACK_COLOR = 'bg-gray-100 text-gray-700';

/**
 * Tailwind classes for a role badge, chosen by the hierarchy level's name.
 * The admin Users tab and the Manage Members dialog both use this, so a role
 * is the same color in both.
 */
export function getRoleBadgeColor(levels: LevelRef[], hierarchyLevelId: string): string {
  const level = levels.find((l) => l.id === hierarchyLevelId);
  if (!level) return FALLBACK_COLOR;

  const name = level.name.toLowerCase();
  if (name.includes('vp')) return 'bg-purple-100 text-purple-700';
  if (name.includes('director')) return 'bg-blue-100 text-blue-700';
  if (name.includes('manager')) return 'bg-green-100 text-green-700';
  if (name.includes('lead')) return 'bg-yellow-100 text-yellow-700';
  return FALLBACK_COLOR;
}

/** The role's display name, or the raw level id when the level is unknown. */
export function getRoleLabel(levels: LevelRef[], hierarchyLevelId: string): string {
  return levels.find((l) => l.id === hierarchyLevelId)?.name ?? hierarchyLevelId;
}
