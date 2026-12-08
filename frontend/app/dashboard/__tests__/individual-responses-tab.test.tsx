/**
 * The Individual Responses tab shows members' own surveys only. The team
 * lead's Post-Workshop Survey (the team's consensus) is not listed there and
 * does not feed the Team Average row under the matrix.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import DashboardPage from '../page';

const router = { push: vi.fn() };
vi.mock('next/navigation', () => ({ useRouter: () => router }));

const authenticatedFetch = vi.fn();
vi.mock('@/lib/auth', () => ({
  getCurrentUser: () => ({ id: 'lead', name: 'Lead', hierarchyLevelId: 'level-4', teamIds: ['t1'] }),
  logout: vi.fn(),
  authenticatedFetch: (...args: unknown[]) => authenticatedFetch(...args),
}));

vi.mock('@/lib/org-config', () => ({
  getOrgConfig: () => ({ companyName: 'Acme' }),
  getHierarchyLevel: () => ({ id: 'level-4', name: 'Team Lead' }),
  getUserPermissions: () => ({}),
}));

vi.mock('@/lib/api/teams', () => ({
  getLedTeams: vi.fn().mockResolvedValue([{ id: 't1', name: 'Falcons', isActive: true }]),
  getTeamInfoCached: vi.fn().mockResolvedValue({ id: 't1', name: 'Falcons', cadence: 'half-yearly', members: [] }),
}));

vi.mock('@/lib/api/health-checks', () => ({
  getTeamSubmissionStatus: vi.fn().mockResolvedValue(null),
  getAssessmentPeriods: vi.fn().mockResolvedValue([]),
  checkSurveyEligibility: vi.fn(),
}));

vi.mock('@/components/OnboardingModal', () => ({ default: () => null }));
vi.mock('@/components/ActionItemsTab', () => ({ default: () => null }));

const session = (sessionId: string, userName: string, surveyType: string, score: number) => ({
  sessionId,
  userId: sessionId,
  userName,
  date: '2026-03-01T00:00:00Z',
  surveyType,
  dimensions: [{ dimensionId: 'mission', score, trend: 'stable', comment: '' }],
});

// Two members score 3 and 1 (average 2.0). The post-workshop consensus is 3:
// counting it would move the average to 2.3.
const RESPONSES = [
  session('s1', 'Alice', 'individual', 3),
  session('s2', 'Bob', 'individual', 1),
  session('s3', 'Lead Consensus', 'post_workshop', 3),
];

describe('Team Lead dashboard: Individual Responses tab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) }));
    authenticatedFetch.mockImplementation(async (url: string) =>
      String(url).includes('/dashboard/individual-responses')
        ? { ok: true, status: 200, json: async () => ({ responses: RESPONSES }) }
        : { ok: false, status: 404 },
    );
  });

  it('lists members only and leaves the post-workshop survey out of the matrix', async () => {
    const user = userEvent.setup();
    render(<DashboardPage />);
    await user.click(await screen.findByTestId('responses-tab'));

    const section = await screen.findByTestId('responses-section');
    await waitFor(() => expect(within(section).getByText('Alice')).toBeInTheDocument());
    expect(within(section).getByText('Bob')).toBeInTheDocument();
    expect(within(section).queryByText('Lead Consensus')).not.toBeInTheDocument();
    expect(screen.queryByTestId('matrix-score-s3-mission')).not.toBeInTheDocument();
  });

  it('computes the Team Average from member surveys only', async () => {
    const user = userEvent.setup();
    render(<DashboardPage />);
    await user.click(await screen.findByTestId('responses-tab'));

    const averageRow = (await screen.findByText('Team Average')).closest('tr') as HTMLElement;
    expect(within(averageRow).getByText('2.0')).toBeInTheDocument();
    expect(within(averageRow).queryByText('2.3')).not.toBeInTheDocument();
  });
});
