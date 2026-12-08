import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import TeamMembersModal from '../TeamMembersModal';
import { getRoleBadgeColor } from '@/lib/role-badge';

const getTeamMembers = vi.fn();
const addTeamMember = vi.fn();
const removeTeamMember = vi.fn();
const listUsersLite = vi.fn();
const listAllUsers = vi.fn();
const listHierarchyLevels = vi.fn();

vi.mock('@/lib/api/admin', () => ({
  getTeamMembers: (...a: unknown[]) => getTeamMembers(...a),
  addTeamMember: (...a: unknown[]) => addTeamMember(...a),
  removeTeamMember: (...a: unknown[]) => removeTeamMember(...a),
  listUsersLite: (...a: unknown[]) => listUsersLite(...a),
  // The paginated full listing must no longer be used by this dialog.
  listAllUsers: (...a: unknown[]) => listAllUsers(...a),
  listHierarchyLevels: (...a: unknown[]) => listHierarchyLevels(...a),
}));

const LEVELS = [
  { id: 'level-1', name: 'VP' },
  { id: 'level-2', name: 'Director' },
  { id: 'level-3', name: 'Manager' },
  { id: 'level-4', name: 'Team Lead' },
  { id: 'level-5', name: 'Team Member' },
];

const user = (id: string, fullName: string, hierarchyLevel: string) => ({
  id,
  username: id,
  fullName,
  email: `${id}@test.com`,
  hierarchyLevel,
});

const VERA = user('vp1', 'Vera VP', 'level-1');
const DAN = user('dir1', 'Dan Director', 'level-2');
const MIA = user('mgr1', 'Mia Manager', 'level-3');
const LEE = user('lead1', 'Lee Lead', 'level-4');
const DEV = user('dev1', 'Dev Member', 'level-5');
const ALL_USERS = [VERA, DAN, MIA, LEE, DEV];

const member = (u: (typeof ALL_USERS)[number]) => ({ userId: u.id, userName: u.fullName, email: u.email });
const membersResponse = (...us: (typeof ALL_USERS)[number][]) => ({ members: us.map(member), total: us.length });

/** A promise the test settles by hand, to hold a request open. */
function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const renderModal = (onMembershipChange = vi.fn()) =>
  render(<TeamMembersModal teamId="t1" teamName="Kabini" onClose={vi.fn()} onMembershipChange={onMembershipChange} />);

const availableRows = () => screen.queryAllByTestId('available-user-row');
const availableRow = (name: string) => availableRows().find((r) => within(r).queryByText(name)) as HTMLElement;
const memberRow = (name: string) =>
  screen.queryAllByTestId('member-row').find((r) => within(r).queryByText(name)) as HTMLElement | undefined;
const isPending = (row: HTMLElement) => row.getAttribute('data-pending') === 'true';

const CLICK_TARGETS = [
  { name: 'the person’s name', testId: 'add-member-name-btn' },
  { name: 'the + button', testId: 'add-member-btn' },
];

beforeEach(() => {
  vi.clearAllMocks();
  listUsersLite.mockResolvedValue({ users: ALL_USERS });
  listHierarchyLevels.mockResolvedValue(LEVELS);
  getTeamMembers.mockResolvedValue(membersResponse());
  addTeamMember.mockResolvedValue(undefined);
  removeTeamMember.mockResolvedValue(undefined);
});

describe('Manage Members: role badges', () => {
  it('shows each person’s role label, in the Users tab color, in both lists', async () => {
    getTeamMembers.mockResolvedValue(membersResponse(LEE));
    renderModal();

    await waitFor(() => expect(availableRows()).toHaveLength(4));
    const leadBadge = within(memberRow('Lee Lead')!).getByTestId('role-badge');
    expect(leadBadge).toHaveTextContent('Team Lead');
    expect(leadBadge.className).toContain(getRoleBadgeColor(LEVELS, 'level-4'));

    const expected: Record<string, [string, string]> = {
      'Vera VP': ['VP', 'bg-purple-100 text-purple-700'],
      'Dan Director': ['Director', 'bg-blue-100 text-blue-700'],
      'Mia Manager': ['Manager', 'bg-green-100 text-green-700'],
      'Dev Member': ['Team Member', 'bg-gray-100 text-gray-700'],
    };
    for (const [name, [label, classes]] of Object.entries(expected)) {
      const badge = within(availableRow(name)).getByTestId('role-badge');
      expect(badge).toHaveTextContent(label);
      expect(badge.className).toContain(classes);
    }
  });

  it('shows each person’s email in the picker, from the lightweight listing', async () => {
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(5));
    expect(within(availableRow('Mia Manager')).getByText('mgr1@test.com')).toBeInTheDocument();
  });

  it('falls back to the raw level id on a gray badge when levels fail to load', async () => {
    listHierarchyLevels.mockRejectedValue(new Error('boom'));
    renderModal();

    await waitFor(() => expect(availableRows()).toHaveLength(5));
    const badge = within(availableRow('Vera VP')).getByTestId('role-badge');
    expect(badge).toHaveTextContent('level-1');
    expect(badge.className).toContain('bg-gray-100 text-gray-700');
    expect(screen.queryByText(/boom/)).not.toBeInTheDocument();
  });
});

describe('Manage Members: loading', () => {
  it('loads every user with one lightweight request, not the paginated full listing', async () => {
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(5));
    expect(listUsersLite).toHaveBeenCalledTimes(1);
    expect(listAllUsers).not.toHaveBeenCalled();
  });

  it('shows Current Members as soon as they load, while the picker is still loading', async () => {
    const usersLoad = deferred<{ users: typeof ALL_USERS }>();
    listUsersLite.mockReturnValue(usersLoad.promise);
    getTeamMembers.mockResolvedValue(membersResponse(LEE));
    renderModal();

    await waitFor(() => expect(memberRow('Lee Lead')).toBeDefined());
    expect(screen.queryByTestId('members-loading')).not.toBeInTheDocument();
    expect(screen.getByText('Current Members (1)')).toBeInTheDocument();
    expect(screen.getByTestId('picker-loading')).toBeInTheDocument();
    expect(availableRows()).toHaveLength(0);

    usersLoad.resolve({ users: ALL_USERS });
    await waitFor(() => expect(availableRows()).toHaveLength(4));
    expect(screen.queryByTestId('picker-loading')).not.toBeInTheDocument();
  });

  it('keeps the picker waiting for the members, so it never offers someone already on the team', async () => {
    const membersLoad = deferred<ReturnType<typeof membersResponse>>();
    getTeamMembers.mockReturnValue(membersLoad.promise);
    renderModal();

    await waitFor(() => expect(listUsersLite).toHaveBeenCalled());
    expect(screen.getByTestId('members-loading')).toBeInTheDocument();
    expect(screen.getByTestId('picker-loading')).toBeInTheDocument();
    expect(availableRows()).toHaveLength(0);

    membersLoad.resolve(membersResponse(LEE));
    await waitFor(() => expect(availableRows()).toHaveLength(4));
    expect(availableRow('Lee Lead')).toBeUndefined();
  });

  it('shows a picker error with Retry, and keeps Current Members usable', async () => {
    listUsersLite.mockRejectedValueOnce(new Error('Failed to query users'));
    getTeamMembers.mockResolvedValue(membersResponse(LEE));
    const u = userEvent.setup();
    renderModal();

    expect(await screen.findByTestId('picker-error')).toHaveTextContent('Failed to query users');
    expect(memberRow('Lee Lead')).toBeDefined();

    await u.click(screen.getByTestId('picker-retry-btn'));
    await waitFor(() => expect(availableRows()).toHaveLength(4));
    expect(listUsersLite).toHaveBeenCalledTimes(2);
  });
});

describe('Manage Members: adding a person', () => {
  it.each(CLICK_TARGETS)(
    'clicking $name outlines only that row while saving, then moves the person to Current Members',
    async ({ testId }) => {
      const save = deferred<void>();
      addTeamMember.mockReturnValue(save.promise);
      const onMembershipChange = vi.fn();
      const u = userEvent.setup();
      renderModal(onMembershipChange);
      await waitFor(() => expect(availableRows()).toHaveLength(5));

      await u.click(within(availableRow('Mia Manager')).getByTestId(testId));

      // While the save is open: only Mia's row is outlined, and nothing has moved yet.
      const pendingRows = availableRows().filter(isPending);
      expect(pendingRows).toHaveLength(1);
      expect(pendingRows[0]).toBe(availableRow('Mia Manager'));
      expect(pendingRows[0]).toHaveAttribute('aria-busy', 'true');
      expect(pendingRows[0].className).toContain('ring-1 ring-inset ring-indigo-400');
      for (const row of availableRows().filter((r) => r !== pendingRows[0])) {
        expect(row.className).not.toContain('ring-indigo-400');
      }
      expect(screen.queryAllByTestId('member-row')).toHaveLength(0);
      expect(addTeamMember).toHaveBeenCalledTimes(1);
      expect(addTeamMember).toHaveBeenCalledWith('t1', 'mgr1');

      // The save succeeds: the server now lists Mia as a member.
      getTeamMembers.mockResolvedValue(membersResponse(MIA));
      save.resolve();

      await waitFor(() => expect(memberRow('Mia Manager')).toBeDefined());
      expect(memberRow('Mia Manager')!.className).toContain('bg-gray-50 ring-1 ring-inset ring-indigo-200');
      expect(availableRow('Mia Manager')).toBeUndefined();
      expect(availableRows()).toHaveLength(4);
      expect(availableRows().filter(isPending)).toHaveLength(0);
      expect(onMembershipChange).toHaveBeenCalledTimes(1);
    },
  );

  it.each(CLICK_TARGETS)(
    'a failed add via $name clears the outline, keeps the person in the add list and allows a retry',
    async ({ testId }) => {
      const save = deferred<void>();
      addTeamMember.mockReturnValueOnce(save.promise);
      const u = userEvent.setup();
      renderModal();
      await waitFor(() => expect(availableRows()).toHaveLength(5));

      await u.click(within(availableRow('Mia Manager')).getByTestId(testId));
      expect(isPending(availableRow('Mia Manager'))).toBe(true);

      save.reject(new Error('Failed to add team member'));

      expect(await screen.findByText('Failed to add team member')).toBeInTheDocument();
      expect(isPending(availableRow('Mia Manager'))).toBe(false);
      expect(availableRow('Mia Manager').className).not.toContain('ring-indigo-400');
      expect(screen.queryAllByTestId('member-row')).toHaveLength(0);

      await u.click(within(availableRow('Mia Manager')).getByTestId(testId));
      await waitFor(() => expect(addTeamMember).toHaveBeenCalledTimes(2));
    },
  );

  it('ignores further clicks, on any row, while an add is saving', async () => {
    const save = deferred<void>();
    addTeamMember.mockReturnValue(save.promise);
    const u = userEvent.setup();
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(5));

    await u.click(within(availableRow('Mia Manager')).getByTestId('add-member-name-btn'));
    await u.click(within(availableRow('Mia Manager')).getByTestId('add-member-btn'));
    await u.click(within(availableRow('Dan Director')).getByTestId('add-member-btn'));

    expect(addTeamMember).toHaveBeenCalledTimes(1);
    expect(availableRows().filter(isPending)).toEqual([availableRow('Mia Manager')]);
    save.resolve();
    await waitFor(() => expect(availableRows().filter(isPending)).toHaveLength(0));
  });
});

describe('Manage Members: refreshing after a change', () => {
  it('refetches only the team’s members after an add and a remove, never the user list', async () => {
    const u = userEvent.setup();
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(5));
    expect(getTeamMembers).toHaveBeenCalledTimes(1);

    getTeamMembers.mockResolvedValue(membersResponse(MIA));
    await u.click(within(availableRow('Mia Manager')).getByTestId('add-member-btn'));
    await waitFor(() => expect(memberRow('Mia Manager')).toBeDefined());

    getTeamMembers.mockResolvedValue(membersResponse());
    await u.click(within(memberRow('Mia Manager')!).getByTestId('remove-member-btn'));
    await waitFor(() => expect(memberRow('Mia Manager')).toBeUndefined());

    expect(getTeamMembers).toHaveBeenCalledTimes(3); // open, after add, after remove
    expect(listUsersLite).toHaveBeenCalledTimes(1);
    expect(listHierarchyLevels).toHaveBeenCalledTimes(1);
    expect(listAllUsers).not.toHaveBeenCalled();
    // The picker updated from the list it already had: Mia is offered again.
    expect(availableRow('Mia Manager')).toBeDefined();
  });
});

describe('Manage Members: row styling', () => {
  it('keeps hover (no ring), the saving outline and keyboard focus (a stronger ring) distinct', async () => {
    getTeamMembers.mockResolvedValue(membersResponse(LEE));
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(4));

    const current = memberRow('Lee Lead')!;
    const available = availableRow('Mia Manager');
    expect(available.className).toContain('hover:bg-gray-50');
    expect(available.className).not.toMatch(/ring-indigo-(200|400)/);
    expect(current.className).not.toContain('hover:');
    // Inset rings only: no border that would change the row's size.
    expect(current.className).not.toMatch(/\bborder\b/);

    for (const control of [
      within(available).getByTestId('add-member-name-btn'),
      within(available).getByTestId('add-member-btn'),
      within(current).getByTestId('remove-member-btn'),
    ]) {
      expect(control.className).toContain('focus-visible:ring-2');
      expect(control.className).toContain('focus-visible:ring-indigo-500');
    }
  });

  it('clears the member outline when the person is removed', async () => {
    getTeamMembers.mockResolvedValueOnce(membersResponse(LEE));
    const u = userEvent.setup();
    renderModal();
    await waitFor(() => expect(availableRows()).toHaveLength(4));
    expect(memberRow('Lee Lead')!.className).toContain('ring-indigo-200');

    getTeamMembers.mockResolvedValue(membersResponse());
    await u.click(within(memberRow('Lee Lead')!).getByTestId('remove-member-btn'));

    await waitFor(() => expect(screen.queryAllByTestId('member-row')).toHaveLength(0));
    expect(removeTeamMember).toHaveBeenCalledWith('t1', 'lead1');
    expect(screen.getByTestId('no-members-msg')).toBeInTheDocument();
    expect(availableRow('Lee Lead').className).not.toMatch(/ring-indigo-(200|400)/);
  });
});
