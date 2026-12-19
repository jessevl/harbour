/**
 * @file UsualWeek.test.tsx
 * @description The usual week with gaps in it: a child whose rules start later (five empty days) and a week with a day off and a morning-only day keep their empty slots instead of failing, and the pieces that are there are named. A household without children says where to add them, children without a usual week get Add care, and the helpers card without helpers says where to add them.
 */
import { render, screen } from '@testing-library/react';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import type { CarePlan, UsualCell } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { peopleById } from '@/ui/care/careWords';
import { HelperCard } from './HelperCard';
import { UsualWeek } from './UsualWeek';

vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => false }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => <a href={href} className={className}>{children}</a> }));
vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));
const openForm = vi.hoisted(() => vi.fn());
vi.mock('./useCareForm', () => ({ useOpenCareForm: () => openForm }));

const kid = (id: string, name: string): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const kids = [kid('n', 'Nina'), kid('s', 'Tim')];

function plan(usual: Record<string, UsualCell[]>): CarePlan {
  return { usual: { A: usual, B: usual }, weeks: 'every', careDaysPerWeek: 0, helperDays: [], nextAway: null, places: [] };
}

describe('UsualWeek', () => {
  beforeAll(() => registerHarbourIcons());

  it('shows a child whose care starts later, and empty halves, without failing', () => {
    render(<UsualWeek plan={plan({ n: [{}, {}, {}, {}, {}], s: [{ full: 'day' }, {}, { am: 'pre' }, { am: 'school', pm: 'bso' }, { pm: 'bso' }] })} kids={kids} people={peopleById(kids)} helpers={[]} />);
    expect(screen.getByRole('group', { name: 'Nina' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Tim, Monday: Daycare, full day' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Tim, Wednesday morning: Pre-school' })).toBeInTheDocument();
    expect(screen.queryByRole('img', { name: /Tim, Wednesday afternoon/ })).toBeNull();
    expect(screen.getByRole('img', { name: 'Tim, Friday afternoon: After-school care' })).toBeInTheDocument();
    expect(screen.queryByRole('img', { name: /^Nina/ })).toBeNull();
  });

  it('says where children are added when the household has none', () => {
    render(<UsualWeek plan={plan({})} kids={[]} people={peopleById([])} helpers={[]} canEdit />);
    expect(screen.getByTestId('usual-week-empty')).toHaveTextContent('No children in the household yet');
    expect(screen.getByRole('link', { name: 'Settings › People' })).toHaveAttribute('href', '/settings/people');
    expect(screen.queryByRole('button', { name: 'Add care' })).toBeNull();
  });

  it('offers Add care to an adult when the children have no usual week', () => {
    render(<UsualWeek plan={plan({})} kids={kids} people={peopleById(kids)} helpers={[]} canEdit />);
    expect(screen.getByTestId('usual-week-empty')).toHaveTextContent('No usual week yet');
    screen.getByRole('button', { name: 'Add care' }).click();
    expect(openForm).toHaveBeenCalledWith({ kind: 'add', seed: {} });
  });

  it('says how family who help are added when there are none', () => {
    render(<HelperCard plan={plan({})} helpers={[]} people={peopleById([])} />);
    expect(screen.getByRole('region', { name: 'Family who help' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Family who help' })).toBeInTheDocument();
    expect(screen.getByTestId('helpers-empty')).toHaveTextContent('No family who help yet. Grandparents or a sitter from the Family book are added with Add care');
    expect(screen.queryByRole('list', { name: 'Usual days' })).toBeNull();
  });
});
