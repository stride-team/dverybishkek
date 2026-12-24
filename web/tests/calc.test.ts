import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildMessage, modelUrl, parseMm, phoneLooksValid, sizeWarning, whatsappLink, type CalcDraft } from '../src/lib/calc.ts';

const base: CalcDraft = {
  objectType: 'house', widthMm: 980, heightMm: 2100, sizeUnknown: false,
  model: { name: 'Грань', sku: 'G-01' }, exterior: 'Графит', interior: 'Светлый дуб',
  modelUrl: 'https://gaus.example/raboty/dveri/gran-g01/?ext=grafit-relef&int=dub-svetlyj',
  projectTitle: null, help: false, task: null,
};

test('сообщение повторяет пример макета (PDF, стр. 12)', () => {
  const m = buildMessage(base);
  assert.equal(
    m,
    'Здравствуйте! Хочу узнать стоимость двери «Грань» G–01 для частного дома. Проём примерно 980 × 2100 мм. Снаружи графит, внутри светлый дуб.\n\n' +
      'Подскажите, что входит в цену и сколько времени займёт изготовление?\n\n' +
      'Ссылка на модель: https://gaus.example/raboty/dveri/gran-g01/?ext=grafit-relef&int=dub-svetlyj',
  );
});

test('без размеров, без модели, «помогите подобрать», «как в проекте»', () => {
  const unknown = buildMessage({ ...base, widthMm: null, heightMm: null, sizeUnknown: true, model: null, modelUrl: null, exterior: null, interior: null, objectType: 'apartment' });
  assert.match(unknown, /входной двери для квартиры\. Размеры проёма пока не знаю\./);
  assert.doesNotMatch(unknown, /Ссылка/);
  const help = buildMessage({ ...base, help: true, model: null, modelUrl: null, exterior: null, interior: null, task: 'Узкий проём в старом доме' });
  assert.match(help, /^Здравствуйте! Помогите подобрать входную дверь для частного дома\./);
  assert.match(help, /Задача: Узкий проём в старом доме/);
  const proj = buildMessage({ ...base, projectTitle: 'Графит для частного дома', model: null });
  assert.match(proj, /как в проекте «Графит для частного дома»/);
  assert.match(buildMessage({ ...base, heightMm: null }), /Проём примерно ширина 980 мм\./);
});

test('в сообщении и ссылке нет телефона и имени клиента', () => {
  const draft = { ...base, phone: '+996700111222', name: 'Айбек' } as CalcDraft;
  const msg = buildMessage(draft);
  const link = whatsappLink('996555000000', msg)!;
  for (const secret of ['996700111222', '700111222', 'Айбек', encodeURIComponent('Айбек')]) {
    assert.ok(!msg.includes(secret));
    assert.ok(!link.includes(secret));
  }
});

test('запрос по примеру двери сохраняет название и ссылку на работу', () => {
  const example = { name: 'Модель 10', url: 'https://gaus.example/raboty/#model-10' };
  const message = buildMessage({
    ...base, model: null, modelUrl: null, exterior: null, interior: null, example,
  });
  assert.match(message, /^Здравствуйте! Хочу узнать стоимость двери «Модель 10» для частного дома\./);
  assert.ok(message.endsWith(example.url));
  assert.doesNotMatch(message, /Грань|Графит/);
});

test('ссылка wa.me: только цифры номера, кириллица, ×, переносы строк кодируются', () => {
  const msg = buildMessage(base);
  const link = whatsappLink('+996 (555) 000-000', msg)!;
  assert.ok(link.startsWith('https://wa.me/996555000000?text='));
  const text = link.slice(link.indexOf('?text=') + 6);
  assert.ok(!/[ \n«»×]/.test(text));
  assert.ok(text.includes('%0A%0A'));
  assert.ok(text.includes(encodeURIComponent('×')));
  assert.equal(decodeURIComponent(text), msg);
});

test('whatsappLink: нет номера — нет ссылки', () => {
  assert.equal(whatsappLink(null, 'x'), null);
  assert.equal(whatsappLink('abc', 'x'), null);
});

test('ссылка на модель абсолютная, с ext и int, без лишнего', () => {
  assert.equal(modelUrl('https://gaus.kg/', 'gran-g01', 'a', 'b'), 'https://gaus.kg/raboty/dveri/gran-g01/?ext=a&int=b');
  assert.equal(modelUrl('https://gaus.kg', 'gran-g01'), 'https://gaus.kg/raboty/dveri/gran-g01/');
});

test('размеры: разбор и мягкая проверка', () => {
  assert.equal(parseMm('980 мм'), 980);
  assert.equal(parseMm(''), null);
  assert.equal(parseMm('abc'), null);
  assert.equal(sizeWarning(980, 2100), null);
  assert.equal(sizeWarning(null, null), null);
  assert.match(sizeWarning(98, 2100)!, /Например, 960 × 2050/);
  assert.match(sizeWarning(980, 21000)!, /500 до 3000/);
});

test('телефон: мягкая проверка', () => {
  assert.ok(phoneLooksValid('+996 551 75 45 43'));
  assert.ok(phoneLooksValid('0551754543'));
  assert.ok(!phoneLooksValid('12345'));
});
