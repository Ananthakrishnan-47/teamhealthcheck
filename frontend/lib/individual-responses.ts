/**
 * The Team Lead dashboard's Individual Responses tab shows what each member
 * submitted. The team lead's Post-Workshop Survey records the team's consensus,
 * not a member's answer, so it must not appear there or feed the per-dimension
 * averages under the matrix.
 */
export function excludePostWorkshop<T extends { surveyType?: string }>(responses: T[]): T[] {
  return responses.filter((r) => r.surveyType !== 'post_workshop');
}
