/**
 * @file AppShell.test.tsx
 * @description The shell from the session, whatever the URL: setup while no household exists, sign-in when signed out, the shell when signed in. On desktop the rail lists Mail, Calendar and Contacts with the app switcher (when Yard listed other apps) and Settings at the foot, the pane lists the section’s pages (Mail asks for an account when there is none; the calendar has its own pane); `/` leads to the calendar; the old Today, Family, Care and Meals addresses lead to where their parts live (the calendar, Settings › Care plan); the rail stands on the canvas and one paper card holds the docked pane (an `aside` named after the section) and the stage. On a phone it is the docked phone bar (the mark, the title with the sync dot after it, the tools) and the three-tab bar, decided by width.
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { createAppRouter } from '@/router';
import { resetSuiteApps } from '@frameer/shell/parts';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useNavigationStore } from '@/stores/navigationStore';

const api = vi.hoisted(() => ({
  getConfig: vi.fn(),
  isAuthenticated: vi.fn(() => true),
  getHousehold: vi.fn(),
  subscribeHousehold: vi.fn(() => Promise.resolve(() => Promise.resolve())),
  onAuthChange: vi.fn(() => () => undefined),
  onAuthError: vi.fn(() => () => undefined),
  pb: {
    authStore: { record: { id: 'u1', name: 'Jelle', email: 'jelle@harbour.test' }, clear: vi.fn(), isValid: true },
    collection: () => ({ authRefresh: () => Promise.resolve({ record: { id: 'u1', name: 'Jelle', email: 'jelle@harbour.test' } }) }),
  },
}));

const suite = vi.hoisted(() => ({
  loadSuiteApps: vi.fn(() => Promise.resolve({ apps: [] as unknown[] })),
  // Standalone: the account menu asks whether Yard manages this Harbour.
  fetchSuiteInfo: vi.fn(() => Promise.resolve({ managed: false, yardUrl: '', clientId: 'harbour', public: false })),
  STANDALONE: { managed: false, yardUrl: '', clientId: 'harbour', public: false },
}));
vi.mock('@/api/suiteApi', () => suite);
vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
// The clay pictures draw on a canvas, which jsdom does not have.
vi.mock('@/pictures', () => ({ SectionPicture: ({ section }: { section: string }) => <span data-testid={`picture-${section}`} /> }));

const household = {
  id: 'h1',
  name: 'The Verbeek home',
  timeZone: 'Europe/Amsterdam',
  people: [
    { id: 'u1', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'jelle@harbour.test', hasSignIn: true, birthDate: '', schoolGroup: '' },
    { id: 'u2', name: 'Mila', initial: 'M', hue: 'orange', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' },
  ],
};

function setWidth(phone: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: phone && query.includes('max-width: 767px'),
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
}

function renderAt(path: string) {
  const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }));
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  registerHarbourIcons();
  setWidth(false);
  useAuthStore.setState({ phase: 'starting', me: null, errorMessage: null, sessionExpired: false });
  useHouseholdStore.getState().stop();
  api.getConfig.mockResolvedValue({ version: 'test', serverName: 'harbour.test', needsSetup: false, fake: true, davUrl: '', publicUrl: '', contact: '' });
  api.isAuthenticated.mockReturnValue(true);
  api.getHousehold.mockResolvedValue(household);
});

describe('the session decides', () => {
  it('shows the setup screen while no household exists, whatever the path', async () => {
    api.getConfig.mockResolvedValue({ version: 'test', serverName: '', needsSetup: true, fake: false, davUrl: '', publicUrl: '', contact: '' });
    renderAt('/mail');
    expect(await screen.findByRole('heading', { name: 'Welcome to Harbour' })).toBeInTheDocument();
    expect(screen.queryByTestId('rail')).not.toBeInTheDocument();
  });

  it('shows the sign-in form when signed out', async () => {
    api.isAuthenticated.mockReturnValue(false);
    renderAt('/calendar');
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeInTheDocument();
  });

  it('asks to try again when the server did not answer', async () => {
    api.isAuthenticated.mockReturnValue(false);
    api.getConfig.mockRejectedValue(new TypeError('fetch failed'));
    renderAt('/calendar');
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});

describe('desktop shell', () => {
  it('leads / to the calendar and lists the three sections in order, with the app switcher (when Yard listed other apps) and Settings at the foot', async () => {
    renderAt('/');
    const rail = await screen.findByTestId('rail');
    const sections = within(within(rail).getByRole('navigation', { name: 'Sections' })).getAllByRole('link');
    expect(sections.map((a) => a.getAttribute('aria-label'))).toEqual(['Mail', 'Calendar', 'Contacts']);
    expect(sections.map((a) => a.getAttribute('href'))).toEqual(['/mail', '/calendar', '/contacts']);
    expect(within(rail).getByRole('link', { name: 'Settings' })).toHaveAttribute('href', '/settings');
    expect(within(rail).getByRole('link', { name: 'Calendar' })).toHaveAttribute('aria-current', 'page');
    expect(within(rail).getByRole('button', { name: /^Account/ })).toBeInTheDocument();
    // Sync is the dot after the title, not a picture in the rail.
    expect(within(rail).queryByRole('img', { name: 'Everything is saved' })).not.toBeInTheDocument();
    // While the pane docks the dot follows the section's name in the pane heading, not the bar.
    const head = (await screen.findByRole('complementary', { name: 'Calendar' })).querySelector('[data-frame-pane-head]') as HTMLElement;
    expect(within(head).getByRole('img', { name: 'Everything is saved' })).toBeInTheDocument();
    expect(within(document.querySelector<HTMLElement>('[data-docked-bar]') as HTMLElement).queryByRole('img', { name: 'Everything is saved' })).not.toBeInTheDocument();
    expect(within(rail).queryByTestId('app-switcher')).not.toBeInTheDocument();
  });

  it('puts the rail foot in the suite order: the app switcher, Settings, then the account last', async () => {
    suite.loadSuiteApps.mockResolvedValueOnce({ apps: [{ id: 'drift', name: 'Drift', url: 'https://drift.home' }] });
    resetSuiteApps();
    renderAt('/');
    const rail = await screen.findByTestId('rail');
    const switcher = await within(rail).findByTestId('app-switcher');
    const settings = within(rail).getByRole('link', { name: 'Settings' });
    const account = within(rail).getByRole('button', { name: /^Account/ });
    expect(switcher.compareDocumentPosition(settings) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(settings.compareDocumentPosition(account) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it.each([
    ['/mail', 'No mail account yet', 'Inbox'],
  ])('%s has its pane and, with no account, says how to add one', async (path, title, row) => {
    renderAt(path);
    expect(await screen.findByText(title)).toBeInTheDocument();
    expect(within(screen.getByTestId('pane')).getByText(row)).toBeInTheDocument();
    // The combined boxes sit under a kicker that says so.
    expect(within(screen.getByTestId('pane')).getByText('All accounts')).toBeInTheDocument();
  });

  it('has a Search button after the mark that opens the command palette', async () => {
    renderAt('/contacts');
    const rail = await screen.findByTestId('rail');
    const search = within(rail).getByRole('button', { name: /^Search [(]/ });
    expect(search).toHaveAttribute('aria-haspopup', 'dialog');
    fireEvent.click(search);
    expect(await screen.findByRole('combobox')).toBeInTheDocument();
  });

  it.each([
    ['/today', '/calendar', ''],
    ['/family', '/calendar', ''],
    ['/family/today', '/calendar', ''],
    ['/family/meals', '/calendar', ''],
    ['/family/care', '/settings/care-plan', ''],
    ['/family/care/plan', '/settings/care-plan', ''],
    ['/family/care/today', '/calendar', ''],
    ['/care', '/settings/care-plan', ''],
    ['/care?day=2026-11-12', '/calendar', '?date=2026-11-12'],
    ['/care/today', '/calendar', ''],
    ['/care/today?date=2026-11-11', '/calendar', '?date=2026-11-11'],
    ['/meals', '/calendar', ''],
    ['/meals?week=2026-11-09&day=2026-11-14', '/calendar', '?date=2026-11-14'],
  ])('sends the old address %s to %s%s', async (from, to, search) => {
    const router = renderAt(from);
    await waitFor(() => expect(router.state.location.pathname).toBe(to));
    // The calendar writes its day and view into the address as it opens; the day the old address named is kept.
    expect(router.state.location.searchStr).toContain(search);
  });

  it('/calendar has the mini month and the People toggles in its pane, and no empty state', async () => {
    renderAt('/calendar');
    const pane = await screen.findByTestId('pane');
    expect(await within(pane).findByRole('group', { name: 'Mini month' })).toBeInTheDocument();
    expect(within(pane).getByRole('region', { name: 'People' })).toBeInTheDocument();
    expect(screen.queryByText('Nothing on the calendar yet')).not.toBeInTheDocument();
  });

  it('/contacts has the address book pane and no empty state', async () => {
    renderAt('/contacts');
    expect(await screen.findByTestId('contacts-pane')).toBeInTheDocument();
    expect(screen.queryByText('No contacts yet')).not.toBeInTheDocument();
  });

  it('lists the household in the calendar pane', async () => {
    renderAt('/calendar');
    expect(await within(await screen.findByTestId('pane')).findByText('Mila')).toBeInTheDocument();
  });

  it('puts the rail on the canvas and the docked pane and the stage on one paper card', async () => {
    renderAt('/calendar');
    const frame = await screen.findByTestId('app-frame');
    const card = frame.querySelector('[data-frame-card]');
    // The rail has no card of its own: it stands on the canvas, outside the card.
    expect(frame).toHaveClass('bg-[var(--canvas)]');
    expect(card).not.toContainElement(screen.getByTestId('rail'));
    // The card is white (--paper) on purpose, not because .paper-surface happens to win; the pane is its first column, named after the section, then the stage.
    expect(card).toHaveClass('paper-surface', 'bg-[var(--paper)]');
    const pane = screen.getByRole('complementary', { name: 'Calendar' });
    expect(card?.firstElementChild).toBe(pane);
    expect(pane).toContainElement(await screen.findByTestId('pane'));
    expect(card).toContainElement(document.getElementById('main'));
  });

  it('names the section once: in the pane heading row, in line with the bar, and not again as the first crumb', async () => {
    renderAt('/calendar');
    const pane = await screen.findByRole('complementary', { name: 'Calendar' });
    const head = pane.querySelector('[data-frame-pane-head]') as HTMLElement;
    expect(within(head).getByRole('heading', { level: 2, name: 'Calendar' })).toBeInTheDocument();
    // The pane's content draws no heading of its own.
    expect(within(await screen.findByTestId('pane')).queryByRole('heading', { level: 2, name: 'Calendar' })).not.toBeInTheDocument();
    const bar = document.querySelector('[data-docked-bar]') as HTMLElement;
    expect(within(bar).queryByText('Calendar')).not.toBeInTheDocument();
    // With no crumb to name it, the stage is named after the section.
    expect(screen.getByRole('main', { name: 'Calendar' })).toBeInTheDocument();
  });

  it('puts Write a mail in the pane heading row on /mail', async () => {
    renderAt('/mail');
    const pane = await screen.findByRole('complementary', { name: 'Mail' });
    const head = pane.querySelector('[data-frame-pane-head]') as HTMLElement;
    expect(within(head).getByRole('heading', { level: 2, name: 'Mail' })).toBeInTheDocument();
    expect(await within(head).findByRole('button', { name: 'Write a mail' })).toBeInTheDocument();
  });

  it("keeps the view's tools in the bar while the side panel is open, with the hide toggle above the panel", async () => {
    renderAt('/calendar');
    expect(await screen.findByRole('toolbar', { name: 'Tools' })).toBeInTheDocument();
    // The calendar closes an empty panel as it opens; the person's own toggle opens it again.
    act(() => useNavigationStore.setState({ sidePanelOpen: true }));
    expect(await screen.findByRole('button', { name: 'Hide side panel' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show side panel' })).not.toBeInTheDocument();
    useNavigationStore.setState({ sidePanelOpen: false });
  });

  it.each(['/mail', '/contacts', '/settings', '/settings/care-plan'])('%s has no side panel toggle, even when the panel was left open', async (path) => {
    useNavigationStore.setState({ sidePanelOpen: true });
    renderAt(path);
    expect(await screen.findByRole('toolbar', { name: 'Tools' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show side panel' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Hide side panel' })).not.toBeInTheDocument();
    expect(screen.queryByTestId('side-panel')).not.toBeInTheDocument();
    useNavigationStore.setState({ sidePanelOpen: false });
  });

  it.each(['/calendar'])('keeps the side panel toggle on %s', async (path) => {
    renderAt(path);
    expect(await screen.findByRole('button', { name: 'Show side panel' })).toBeInTheDocument();
  });

  it('floats the pane in a compact window instead of docking it', async () => {
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({ matches: query.includes('min-width: 768px') && query.includes('max-width: 1100px'), media: query, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    renderAt('/calendar');
    await screen.findByTestId('rail');
    expect(screen.queryByTestId('pane')).not.toBeInTheDocument();
    // The card is the stage alone.
    expect(screen.getByTestId('app-frame').querySelector('[data-frame-card]')?.firstElementChild).toHaveAttribute('data-frame-stage');
    // With no pane beside it to name the section, the breadcrumb starts with it again.
    expect(within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByText('Calendar')).toBeInTheDocument();
  });
});

describe('phone shell', () => {
  it('decides by width: the docked bar with the title and its tools, and four tabs round the create button, People leading to the contacts', async () => {
    setWidth(true);
    // The server answers its health check, so a slow render does not race the dot into "not reachable" (jsdom has no server).
    const realFetch = globalThis.fetch;
    globalThis.fetch = vi.fn((input: RequestInfo | URL) => (String(input).endsWith('/api/health') ? Promise.resolve(new Response('{}', { status: 200 })) : realFetch(input)));
    renderAt('/contacts');
    expect(await screen.findByTestId('large-title')).toHaveTextContent('People');
    expect(screen.queryByTestId('rail')).not.toBeInTheDocument();
    const tabs = within(screen.getByTestId('phone-tabs')).getAllByRole('link');
    expect(tabs.map((a) => a.textContent)).toEqual(['Mail', 'Calendar', 'People', 'Settings']);
    expect(tabs[2]).toHaveAttribute('href', '/contacts');
    expect(tabs[2]).toHaveAttribute('aria-current', 'page');
    expect(tabs[3]).toHaveAttribute('href', '/settings');
    // The create button sits in the middle, two tabs each side, and does what the page names (People: New contact).
    const bar = screen.getByTestId('phone-tabs');
    const fab = await within(bar).findByRole('button', { name: 'New contact' });
    expect([...bar.children].indexOf(fab.closest('[data-testid="create-fab"]') as Element)).toBe(2);
    const tools = screen.getByRole('toolbar', { name: 'Tools' });
    // The sync dot sits after the title, outside the tools.
    expect(await screen.findByRole('img', { name: 'Everything is saved' })).toBeInTheDocument();
    expect(within(tools).queryByRole('img', { name: 'Everything is saved' })).not.toBeInTheDocument();
    // Settings is a tab, not a tool.
    expect(within(tools).queryByRole('link', { name: 'Settings' })).not.toBeInTheDocument();
    expect(document.getElementById('main')).toHaveClass('paper-surface');
    globalThis.fetch = realFetch;
  });

  it('ends the phone Settings page with the other suite apps, and shows none without one', async () => {
    setWidth(true);
    suite.loadSuiteApps.mockResolvedValueOnce({ apps: [{ id: 'drift', name: 'Drift', url: 'https://drift.home' }] });
    resetSuiteApps();
    renderAt('/settings');
    const list = await screen.findByTestId('suite-apps-list');
    expect(within(list).getByRole('link', { name: /Drift/ })).toHaveAttribute('href', 'https://drift.home');
  });

  it('shows no suite apps list on the phone Settings page when no other app is installed', async () => {
    setWidth(true);
    resetSuiteApps();
    renderAt('/settings');
    await screen.findByTestId('large-title');
    await waitFor(() => expect(suite.loadSuiteApps).toHaveBeenCalled());
    expect(screen.queryByTestId('suite-apps-list')).not.toBeInTheDocument();
  });
});

describe('Settings', () => {
  const member = { ...household, people: household.people.map((p) => (p.id === 'u1' ? { ...p, admin: false } : p)) };

  it('lists the pages on a phone in their groups, and searches them', async () => {
    setWidth(true);
    renderAt('/settings');
    const server = await screen.findByRole('region', { name: 'Connections and server' });
    expect(within(server).getByRole('link', { name: /Backups/ })).toHaveAttribute('href', '/settings/backups');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search settings' }), { target: { value: 'dinner' } });
    const found = screen.getByRole('region', { name: 'Matching settings' });
    expect(within(found).getByRole('link', { name: /Dinner time/ })).toHaveAttribute('href', '/settings/week');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search settings' }), { target: { value: 'zzz' } });
    expect(screen.getByText('No settings match “zzz”.')).toBeInTheDocument();
  });

  it('hides Storage and Backups from someone who is not an admin, in the list and in search', async () => {
    setWidth(true);
    api.getHousehold.mockResolvedValue(member);
    renderAt('/settings');
    const server = await screen.findByRole('region', { name: 'Connections and server' });
    await waitFor(() => expect(within(server).queryByRole('link', { name: /Backups/ })).toBeNull());
    expect(within(server).queryByRole('link', { name: /Storage/ })).toBeNull();
    for (const query of ['nightly', 'disk']) {
      fireEvent.change(screen.getByRole('searchbox', { name: 'Search settings' }), { target: { value: query } });
      expect(screen.getByText(`No settings match “${query}”.`)).toBeInTheDocument();
    }
  });

  it('says who a page is for when its address is opened, and leads a moved address on', async () => {
    api.getHousehold.mockResolvedValue(member);
    renderAt('/settings/backups');
    expect(await screen.findByTestId('settings-not-yours')).toHaveTextContent('For the household’s admins.');
    cleanup();
    const router = renderAt('/settings/family-space');
    await waitFor(() => expect(router.state.location.pathname).toBe('/settings/week'));
    cleanup();
    renderAt('/settings/nope');
    expect(await screen.findByTestId('settings-not-found')).toBeInTheDocument();
  });
});
