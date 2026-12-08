'use client';

import { useState, useEffect, useRef, useCallback } from 'react';
import { X, AlertCircle, Loader2, Plus, Trash2, Search } from 'lucide-react';
import {
  getTeamMembers,
  addTeamMember,
  removeTeamMember,
  listUsersLite,
  listHierarchyLevels,
  type TeamMemberAdmin,
  type UserLite,
  type HierarchyLevel,
} from '@/lib/api/admin';
import { getRoleBadgeColor, getRoleLabel } from '@/lib/role-badge';

/**
 * A person's role, as a compact badge. Colors come from the same mapping the
 * Users tab uses; the label is text, so color is never the only cue.
 */
function RoleBadge({ levels, levelId }: { levels: HierarchyLevel[]; levelId: string | undefined }) {
  if (!levelId) return null;
  const label = getRoleLabel(levels, levelId);
  return (
    <span
      className={`shrink-0 px-2 py-0.5 rounded-full text-xs font-medium ${getRoleBadgeColor(levels, levelId)}`}
      data-testid="role-badge"
      title={`Role: ${label}`}
    >
      {label}
    </span>
  );
}

// Row outlines are inset rings: they add no size, so nothing shifts.
// - A current member keeps the gray background with a light ring.
// - The add-list row whose add is saving gets a slightly stronger ring until
//   the save finishes; no other row is marked.
// Hover and keyboard focus look different: hover has no ring, focus is a
// stronger ring on the control itself.
const SELECTED_ROW = 'bg-gray-50 ring-1 ring-inset ring-indigo-200';
const PENDING_ROW = 'ring-1 ring-inset ring-indigo-400';
const FOCUS_RING = 'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500';

interface TeamMembersModalProps {
  teamId: string;
  teamName: string;
  onClose: () => void;
  /**
   * Called after a membership change has been saved (add or remove), not
   * merely when the modal closes: anything caching per-user team membership,
   * such as the admin Users list, is stale from that moment.
   */
  onMembershipChange?: () => void;
}

export default function TeamMembersModal({
  teamId,
  teamName,
  onClose,
  onMembershipChange,
}: TeamMembersModalProps) {
  const [members, setMembers] = useState<TeamMemberAdmin[]>([]);
  const [membersLoading, setMembersLoading] = useState(true);
  // Everyone who can be added, plus role names for the badges. Loaded once
  // per dialog: adding or removing a member does not change it.
  const [users, setUsers] = useState<UserLite[]>([]);
  const [levels, setLevels] = useState<HierarchyLevel[]>([]);
  const [usersLoading, setUsersLoading] = useState(true);
  const [usersError, setUsersError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  // The person whose add is saving; their add-list row is outlined.
  const [pendingAddUserId, setPendingAddUserId] = useState<string | null>(null);
  const [removingUserId, setRemovingUserId] = useState<string | null>(null);

  // Each load gets a number; a response is applied only if no newer load (or
  // unmount, or team change) has started since, so a slow earlier response
  // can never overwrite fresher data.
  const membersRequestRef = useRef(0);
  const usersRequestRef = useRef(0);

  const loadMembers = useCallback(async () => {
    const requestId = ++membersRequestRef.current;
    try {
      const res = await getTeamMembers(teamId);
      if (requestId !== membersRequestRef.current) return;
      setMembers(res.members || []);
    } catch (err) {
      if (requestId !== membersRequestRef.current) return;
      setError(err instanceof Error ? err.message : 'Failed to load members');
    } finally {
      if (requestId === membersRequestRef.current) setMembersLoading(false);
    }
  }, [teamId]);

  // One request for every user (the lightweight listing), not the paginated
  // full listing page by page. Role badges are decoration: if the levels fail
  // to load the picker still works and shows each raw level id on a gray badge.
  const loadUsers = useCallback(async () => {
    const requestId = ++usersRequestRef.current;
    setUsersLoading(true);
    setUsersError(null);
    try {
      const [usersRes, hierarchyLevels] = await Promise.all([
        listUsersLite(),
        listHierarchyLevels().catch((): HierarchyLevel[] => []),
      ]);
      if (requestId !== usersRequestRef.current) return;
      setUsers(usersRes.users ?? []);
      setLevels(hierarchyLevels);
    } catch (err) {
      if (requestId !== usersRequestRef.current) return;
      setUsersError(err instanceof Error ? err.message : 'Failed to load users');
    } finally {
      if (requestId === usersRequestRef.current) setUsersLoading(false);
    }
  }, []);

  useEffect(() => {
    setMembers([]);
    setMembersLoading(true);
    setError(null);
    loadMembers();
    return () => {
      membersRequestRef.current++;
    };
  }, [loadMembers]);

  useEffect(() => {
    loadUsers();
    return () => {
      usersRequestRef.current++;
    };
  }, [loadUsers]);

  // The + button and the person's name both call this. The ref closes the
  // window before the pending state re-renders, so two quick clicks add once.
  const addInFlightRef = useRef(false);

  const handleAddMember = async (userId: string) => {
    if (addInFlightRef.current) return;
    addInFlightRef.current = true;
    setPendingAddUserId(userId);
    setError(null);
    try {
      await addTeamMember(teamId, userId);
      onMembershipChange?.();
      await loadMembers();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to add member');
    } finally {
      addInFlightRef.current = false;
      setPendingAddUserId(null);
    }
  };

  const handleRemoveMember = async (userId: string) => {
    setRemovingUserId(userId);
    setError(null);
    try {
      await removeTeamMember(teamId, userId);
      onMembershipChange?.();
      await loadMembers();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to remove member');
    } finally {
      setRemovingUserId(null);
    }
  };

  const adding = pendingAddUserId !== null;
  const levelByUserId = new Map(users.map((u) => [u.id, u.hierarchyLevel]));
  const memberIds = new Set(members.map((m) => m.userId));
  // The picker also waits for the members, so it never offers someone who is
  // already on the team.
  const pickerLoading = usersLoading || membersLoading;
  const availableUsers = users.filter(
    (u) => !memberIds.has(u.id) && u.fullName.toLowerCase().includes(searchQuery.toLowerCase())
  );

  return (
    <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50 p-4">
      <div
        className="bg-white rounded-xl shadow-xl max-w-2xl w-full max-h-[90vh] overflow-y-auto"
        data-testid="team-members-modal"
      >
        {/* Header */}
        <div className="flex items-center justify-between p-6 border-b">
          <div>
            <h2 className="text-lg font-semibold text-gray-900">
              Manage Members
            </h2>
            <p className="text-sm text-gray-500 mt-1">{teamName}</p>
          </div>
          <button
            onClick={onClose}
            className="text-gray-400 hover:text-gray-600"
            data-testid="close-members-modal"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Body */}
        <div className="p-6">
              {error && (
                <div className="mb-4 p-3 bg-red-50 border border-red-200 rounded-lg flex items-start gap-2">
                  <AlertCircle className="w-4 h-4 text-red-600 mt-0.5" />
                  <p className="text-sm text-red-700">{error}</p>
                </div>
              )}

              {/* Current Members */}
              <h3 className="text-sm font-medium text-gray-700 mb-2">
                Current Members{membersLoading ? '' : ` (${members.length})`}
              </h3>
              {membersLoading ? (
                <div className="flex items-center py-2 mb-6 text-sm text-gray-500" data-testid="members-loading">
                  <Loader2 className="w-4 h-4 animate-spin text-indigo-600" />
                  <span className="ml-2">Loading members...</span>
                </div>
              ) : members.length === 0 ? (
                <p className="text-sm text-gray-400 italic py-2" data-testid="no-members-msg">
                  No members in this team yet.
                </p>
              ) : (
                <div className="space-y-2 mb-6">
                  {members.map((member) => (
                    <div
                      key={member.userId}
                      className={`flex items-center justify-between p-3 rounded-lg ${SELECTED_ROW}`}
                      data-testid="member-row"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <p className="text-sm font-medium text-gray-900 truncate">
                            {member.userName}
                          </p>
                          <RoleBadge levels={levels} levelId={levelByUserId.get(member.userId)} />
                        </div>
                        <p className="text-xs text-gray-500">{member.email}</p>
                      </div>
                      <button
                        onClick={() => handleRemoveMember(member.userId)}
                        disabled={removingUserId === member.userId}
                        className={`rounded text-red-500 hover:text-red-700 disabled:opacity-50 ${FOCUS_RING}`}
                        aria-label={`Remove ${member.userName} from team`}
                        data-testid="remove-member-btn"
                        title="Remove member"
                      >
                        {removingUserId === member.userId ? (
                          <Loader2 className="w-4 h-4 animate-spin" />
                        ) : (
                          <Trash2 className="w-4 h-4" />
                        )}
                      </button>
                    </div>
                  ))}
                </div>
              )}

              {/* Add Member */}
              <h3 className="text-sm font-medium text-gray-700 mb-2">
                Add Member
              </h3>
              <div className="relative mb-3">
                <Search className="absolute left-3 top-1/2 transform -translate-y-1/2 w-4 h-4 text-gray-400" />
                <input
                  type="text"
                  placeholder="Search users..."
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  className="w-full pl-9 pr-4 py-2 border border-gray-300 rounded-lg text-sm text-gray-900 focus:ring-2 focus:ring-indigo-500 focus:border-transparent"
                  data-testid="member-search-input"
                />
              </div>
              <div className="max-h-48 overflow-y-auto space-y-1">
                {pickerLoading ? (
                  <div className="flex items-center py-2 text-sm text-gray-500" data-testid="picker-loading">
                    <Loader2 className="w-4 h-4 animate-spin text-indigo-600" />
                    <span className="ml-2">Loading users...</span>
                  </div>
                ) : usersError ? (
                  <div className="flex items-center gap-2 py-2 text-sm text-red-700" data-testid="picker-error">
                    <AlertCircle className="w-4 h-4 text-red-600" />
                    <span>{usersError}</span>
                    <button
                      type="button"
                      onClick={loadUsers}
                      className={`ml-1 rounded text-indigo-600 underline hover:text-indigo-800 ${FOCUS_RING}`}
                      data-testid="picker-retry-btn"
                    >
                      Retry
                    </button>
                  </div>
                ) : availableUsers.length === 0 ? (
                  <p className="text-sm text-gray-400 italic py-2">
                    {searchQuery ? 'No matching users found.' : 'All users are already members.'}
                  </p>
                ) : (
                  availableUsers.slice(0, 10).map((user) => {
                    const pending = pendingAddUserId === user.id;
                    return (
                      <div
                        key={user.id}
                        className={`flex items-center justify-between p-2 rounded-lg ${pending ? PENDING_ROW : 'hover:bg-gray-50'}`}
                        data-testid="available-user-row"
                        data-pending={pending ? 'true' : undefined}
                        aria-busy={pending || undefined}
                      >
                        {/* A sibling of the + button, not its parent or the row, so one
                            click reaches exactly one handler. */}
                        <button
                          type="button"
                          onClick={() => handleAddMember(user.id)}
                          disabled={adding}
                          className={`min-w-0 flex-1 rounded text-left disabled:opacity-50 ${FOCUS_RING}`}
                          data-testid="add-member-name-btn"
                          aria-label={`Add ${user.fullName} to team`}
                        >
                          <span className="flex items-center gap-2">
                            <span className="text-sm text-gray-900 truncate">{user.fullName}</span>
                            <RoleBadge levels={levels} levelId={user.hierarchyLevel} />
                          </span>
                          <span className="block text-xs text-gray-500">{user.email}</span>
                        </button>
                        <button
                          type="button"
                          onClick={() => handleAddMember(user.id)}
                          disabled={adding}
                          className={`ml-2 rounded text-indigo-600 hover:text-indigo-800 disabled:opacity-50 ${FOCUS_RING}`}
                          data-testid="add-member-btn"
                          title="Add to team"
                          aria-label={`Add ${user.fullName} to team`}
                        >
                          <Plus className="w-4 h-4" />
                        </button>
                      </div>
                    );
                  })
                )}
              </div>
        </div>

        {/* Footer */}
        <div className="flex justify-end p-6 border-t">
          <button
            onClick={onClose}
            className="px-4 py-2 text-gray-700 bg-gray-100 rounded-lg hover:bg-gray-200"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  );
}
