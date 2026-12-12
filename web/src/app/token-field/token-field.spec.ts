import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CharacterApiService } from '../services/character-api.service';
import { WriteTokenService } from '../services/write-token.service';
import { TokenField } from './token-field';

describe('TokenField', () => {
  let fixture: ComponentFixture<TokenField>;
  let token: WriteTokenService;
  const input = () => (fixture.nativeElement as HTMLElement).querySelector('input') as HTMLInputElement;

  beforeEach(async () => {
    localStorage.clear();
    sessionStorage.clear();
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    token = TestBed.inject(WriteTokenService);
    fixture = TestBed.createComponent(TokenField);
    await fixture.whenStable();
  });

  it('lo que se escribe pasa al servicio del token', () => {
    input().value = 'secreto-0123456789';
    input().dispatchEvent(new Event('input'));
    expect(token.token()).toBe('secreto-0123456789');
  });

  it('el campo no muestra el token en claro y no lo ofrece a gestores de contraseñas', () => {
    expect(input().type).toBe('password');
    expect(input().autocomplete).toBe('off');
  });

  it('tiene una etiqueta asociada y avisa de que solo vive en memoria', () => {
    const el = fixture.nativeElement as HTMLElement;
    const label = el.querySelector('label') as HTMLLabelElement;
    expect(label.htmlFor).toBe(input().id);
    expect(label.textContent).toContain('Token de escritura');
    const hint = el.querySelector('#' + input().getAttribute('aria-describedby'));
    expect(hint?.textContent).toContain('memoria');
  });

  it('lo que se escribe en el campo viaja como Authorization: Bearer al comprobar un JSON', () => {
    input().value = 'secreto-0123456789';
    input().dispatchEvent(new Event('input'));

    TestBed.inject(CharacterApiService).check('{}').subscribe();
    const req = TestBed.inject(HttpTestingController).expectOne('/api/characters/check');
    expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
    req.flush({ valid: true });
  });

  it('no guarda el token en el almacenamiento del navegador ni en cookies', () => {
    input().value = 'secreto-0123456789';
    input().dispatchEvent(new Event('input'));
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
    expect(document.cookie).not.toContain('secreto');
    expect(location.href).not.toContain('secreto');
  });

  it('al «recargar» (un servicio nuevo) el campo está vacío', async () => {
    input().value = 'secreto-0123456789';
    input().dispatchEvent(new Event('input'));

    TestBed.resetTestingModule();
    const reloaded = TestBed.createComponent(TokenField);
    await reloaded.whenStable();
    expect((reloaded.nativeElement as HTMLElement).querySelector('input')?.value).toBe('');
    expect(TestBed.inject(WriteTokenService).hasToken()).toBe(false);
  });
});
