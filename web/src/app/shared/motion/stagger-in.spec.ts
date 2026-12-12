import { prefersReducedMotion, staggerIn } from './stagger-in';

function mockMatchMedia(reduced: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: reduced && query.includes('prefers-reduced-motion'),
    media: query,
  }));
}

describe('staggerIn', () => {
  const items = () => [document.createElement('li'), document.createElement('li'), document.createElement('li')];

  afterEach(() => vi.unstubAllGlobals());

  it('anima los elementos con un muelle y un retraso escalonado', () => {
    mockMatchMedia(false);
    const run = vi.fn();
    const els = items();
    staggerIn(els, {}, run as never);
    expect(run).toHaveBeenCalledTimes(1);
    const [targets, keyframes, options] = run.mock.calls[0];
    expect(targets).toEqual(els);
    expect(keyframes).toMatchObject({ opacity: [0, 1] });
    expect(options).toMatchObject({ type: 'spring' });
    expect(options.delay).toBeTypeOf('function');
  });

  it('no anima con movimiento reducido', () => {
    mockMatchMedia(true);
    expect(prefersReducedMotion()).toBe(true);
    const run = vi.fn();
    staggerIn(items(), {}, run as never);
    expect(run).not.toHaveBeenCalled();
  });

  it('no anima una lista vacía', () => {
    mockMatchMedia(false);
    const run = vi.fn();
    staggerIn([], {}, run as never);
    expect(run).not.toHaveBeenCalled();
  });

  it('sin matchMedia (entornos sin navegador) se considera movimiento normal', () => {
    vi.stubGlobal('matchMedia', undefined);
    expect(prefersReducedMotion()).toBe(false);
  });
});
