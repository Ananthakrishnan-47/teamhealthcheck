/**
 * The Team Lead dashboard's pod selector lists only pods the user is the
 * assigned lead of, read from /me/led-teams, never the cookie's teamIds.
 *
 * Fixture mirrors the PodIQ Dev case: Anil leads Kabini and is a Developer on
 * Mysuru, so his cookie lists both pods but he leads only Kabini.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import DashboardPage from '../page';

// Stable router: the page's load effect depends on it, so a new object per
// render would re-run the effect forever.
const router = { push: vi.fn() };
vi.mock('next/navigation', () => ({ useRouter: () => router }));

const authenticatedFetch = vi.fn();
vi.mock('@/lib/auth', () => ({
  // Mysuru sorts first, which is what used to make it the default.
  getCurrentUser: () => ({
    id: 'anil',
    name: 'Anil Vamanpally',
    hierarchyLevelId: 'level-4',
    teamIds: ['mysuru-dev', 'kabini-dev'],
  }),
  logout: vi.fn(),
  authenticatedFetch: (...args: unknown[]) => authenticatedFetch(...args),
}));

vi.mock('@/lib/org-config', () => ({
  getOrgConfig: () => ({ companyName: 'Acme' }),
  getHierarchyLevel: () => ({ id: 'level-4', name: 'Team Lead' }),
  getUserPermissions: () => ({}),
}));

const getLedTeams = vi.fn();
const getTeamInfoCached = vi.fn();
vi.mock('@/lib/api/teams', () => ({
  getLedTeams: (...args: unknown[]) => getLedTeams(...args),
  getTeamInfoCached: (...args: unknown[]) => getTeamInfoCached(...args),
}));

vi.mock('@/lib/api/health-checks', () => ({
  getTeamSubmissionStatus: vi.fn().mockResolvedValue(null),
  getAssessmentPeriods: vi.fn().mockResolvedValue([]),
  checkSurveyEligibility: vi.fn(),
}));

vi.mock('@/components/OnboardingModal', () => ({ default: () => null }));
vi.mock('@/components/ActionItemsTab', () => ({ default: () => null }));

const dashboardTeamIds = () =>
  authenticatedFetch.mock.calls
    .map(([url]) => String(url).match(/\/api\/v1\/teams\/([^/]+)\/dashboard\//)?.[1])
    .filter(Boolean);

describe('Team Lead dashboard: led-pod selector', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    authenticatedFetch.mockResolvedValue({ ok: false, status: 404 });
    getTeamInfoCached.mockResolvedValue({ id: 'x', name: 'x', cadence: 'half-yearly', members: [] });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) }));
  });

  it('shows only the led pod and loads it, ignoring the Developer-only pod in teamIds', async () => {
    getLedTeams.mockResolvedValue([{ id: 'kabini-dev', name: 'Kabini', isActive: true }]);
    render(<DashboardPage />);

    await waitFor(() => expect(screen.getByTestId('led-team-name')).toHaveTextContent('Kabini'));
    expect(screen.queryByTestId('team-selector')).not.toBeInTheDocument();
    await waitFor(() => expect(dashboardTeamIds().length).toBeGreaterThan(0));
    expect(new Set(dashboardTeamIds())).toEqual(new Set(['kabini-dev']));
  });

  it('defaults to the active led pod and lists inactive led pods separately, labelled', async () => {
    // Backend order: active first.
    getLedTeams.mockResolvedValue([
      { id: 'kabini-dev', name: 'Kabini', isActive: true },
      { id: 'mysuru-int', name: 'Mysuru', isActive: false },
    ]);
    render(<DashboardPage />);

    const selector = await screen.findByTestId('team-selector');
    expect(selector).toHaveValue('kabini-dev');
    const inactiveGroup = within(selector).getByRole('group', { name: 'Inactive pods (history)' });
    expect(within(inactiveGroup).getByRole('option', { name: 'Mysuru (Inactive)' })).toBeInTheDocument();
    expect(screen.queryByTestId('inactive-pod-badge')).not.toBeInTheDocument();
  });

  it('labels the page when the only led pod is inactive', async () => {
    getLedTeams.mockResolvedValue([{ id: 'mysuru-int', name: 'Mysuru', isActive: false }]);
    render(<DashboardPage />);

    expect(await screen.findByTestId('inactive-pod-badge')).toBeInTheDocument();
    await waitFor(() => expect(dashboardTeamIds()).toContain('mysuru-int'));
  });

  it('offers no survey on an inactive pod: it is history only', async () => {
    getLedTeams.mockResolvedValue([{ id: 'mysuru-int', name: 'Mysuru', isActive: false }]);
    render(<DashboardPage />);

    expect(await screen.findByTestId('inactive-pod-badge')).toBeInTheDocument();
    expect(screen.queryByTestId('take-survey-button')).not.toBeInTheDocument();
    expect(screen.queryByTestId('post-workshop-survey-button')).not.toBeInTheDocument();
  });

  it('brings the survey buttons back when switching to an active pod', async () => {
    getLedTeams.mockResolvedValue([
      { id: 'kabini-dev', name: 'Kabini', isActive: true },
      { id: 'mysuru-int', name: 'Mysuru', isActive: false },
    ]);
    const user = userEvent.setup();
    render(<DashboardPage />);

    const selector = await screen.findByTestId('team-selector');
    expect(await screen.findByTestId('take-survey-button')).toBeInTheDocument();
    expect(screen.getByTestId('post-workshop-survey-button')).toBeInTheDocument();

    await user.selectOptions(selector, 'mysuru-int');
    expect(screen.queryByTestId('take-survey-button')).not.toBeInTheDocument();
    expect(screen.queryByTestId('post-workshop-survey-button')).not.toBeInTheDocument();

    await user.selectOptions(selector, 'kabini-dev');
    expect(screen.getByTestId('take-survey-button')).toBeInTheDocument();
  });

  it('never falls back to a member-only pod when the user leads none', async () => {
    getLedTeams.mockResolvedValue([]);
    render(<DashboardPage />);

    expect(await screen.findByTestId('no-led-teams')).toBeInTheDocument();
    expect(dashboardTeamIds()).toEqual([]);
  });
});
