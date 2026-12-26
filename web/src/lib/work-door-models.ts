import { routes } from './routes.ts';
import { galleryPhotos, type WorkPhoto } from './work-photos.ts';
import type { Media, Price } from './types';

interface WorkDoorView {
  key: 'exterior' | 'interior';
  label: string;
  media: Media | null;
  original?: string;
  note?: string;
}

export interface WorkDoorModel {
  slug: string;
  name: string;
  href: string;
  price: Price;
  use: string;
  quoteLabel?: string;
  specs: readonly (readonly [string, string])[];
  views: WorkDoorView[];
  photos: WorkPhoto[];
  interiorPhotos?: WorkPhoto[];
}

const model10Slug = 'model-10';
const model5Slug = 'model-5-mirrors';
const technicalSlug = 'technical-door';
const model10Folder = `/doors/${model10Slug}`;
const model5Folder = `/doors/${model5Slug}`;
const technicalFolder = `/doors/${technicalSlug}`;
const widths = [480, 800, 1120];

function cover(slug: string, key: WorkDoorView['key'], alt: string): Media {
  const folder = `/doors/${slug}`;
  return {
    id: `${slug}-${key}`,
    alt,
    width: 1120,
    height: 1400,
    color: '#fff',
    src: `${folder}/${key}.jpg`,
    variants: widths.map((width) => ({
      width,
      height: width * 5 / 4,
      format: 'webp',
      url: `${folder}/${key}-${width}.webp`,
    })),
    frame: null,
    isDemo: false,
  };
}

const model10Photos = galleryPhotos(model10Folder, [
  ['facade', 'Входная дверь на светлом фасаде'],
  ['open-light', 'Открытая дверь со светлой внутренней панелью'],
  ['grey-finish', 'Серая отделка внутренней стороны'],
  ['dark-glazing', 'Тёмная дверь с остеклением'],
  ['front-photo', 'Исходное фото графитовой стороны модели 10'],
  ['inside-photo', 'Исходное фото светлой внутренней стороны модели 10'],
  ['both-sides', 'Лицевая и внутренняя стороны двери рядом'],
  ['graphite-angle', 'Графитовая дверь в три четверти'],
  ['wood-finish', 'Внутренняя панель с отделкой под дерево'],
  ['lock-detail', 'Крупный план ручки и замков'],
  ['brown-door', 'Коричневая двухстворчатая дверь'],
  ['light-wood', 'Светлая панель с отделкой под дерево'],
  ['dark-panel', 'Графитовая дверь с верхней панелью'],
  ['brown-angle', 'Коричневая дверь, ракурс сбоку'],
  ['installed', 'Тёмная дверь в проёме'],
  ['house', 'Входная дверь на фасаде дома'],
  ['transom-front', 'Тёмная дверь со стеклянной фрамугой'],
  ['transom-inside', 'Светлая сторона двери со стеклянной фрамугой'],
]);

const commonUse = 'Для квартиры или частного дома';
const metal = ['Лист металла', '1,8 мм'] as const;
const commonFinishes = [
  ['Изнутри', 'МДФ 12 мм, ламинация экошпоном (ПВХ)'],
  ['Замки', 'Kale 257 и 252, 3-й класс'],
  ['Фурнитура', 'На выбор'],
] as const;

const model10: WorkDoorModel = {
  slug: model10Slug,
  name: 'Модель 10',
  href: `${routes.projects}#${model10Slug}`,
  price: { kind: 'from', amountSom: 42_000 },
  use: commonUse,
  specs: [
    metal,
    ['Снаружи', 'Полимерное покрытие'],
    ...commonFinishes,
  ],
  views: [
    {
      key: 'exterior',
      label: 'Снаружи',
      media: cover(model10Slug, 'exterior', 'Графитовая сторона модели 10 с узкой створкой, верхней панелью и латунной ручкой'),
      original: `${model10Folder}/front-photo.webp`,
    },
    {
      key: 'interior',
      label: 'Изнутри',
      media: cover(model10Slug, 'interior', 'Модель 10 изнутри, со светлыми филёнками и глухой верхней панелью'),
      original: `${model10Folder}/inside-photo.webp`,
      note: 'Визуализация по парному фото',
    },
  ],
  photos: model10Photos,
};

const model5Mirrors: WorkDoorModel = {
  slug: model5Slug,
  name: 'Модель 5 зеркал',
  href: `${routes.projects}#${model5Slug}`,
  price: { kind: 'from', amountSom: 46_000 },
  use: commonUse,
  specs: [
    metal,
    ['Снаружи', 'Полимерное покрытие, пять рядов зеркальных вставок'],
    ...commonFinishes,
  ],
  views: [
    {
      key: 'exterior',
      label: 'Снаружи',
      media: cover(model5Slug, 'exterior', 'Тёмная двустворчатая дверь с пятью рядами зеркальных вставок и остеклением сверху'),
      original: `${model5Folder}/double-leaf.webp`,
    },
    {
      key: 'interior',
      label: 'Изнутри',
      media: null,
    },
  ],
  photos: galleryPhotos(model5Folder, [
    ['double-leaf', 'Двустворчатая дверь с зеркальными вставками и остеклением сверху'],
    ['single-leaf', 'Одностворчатая дверь с пятью зеркальными вставками крупным планом'],
    ['brick-facade', 'Дверь с пятью зеркальными вставками в кирпичном проёме'],
  ]),
};

const technicalDoor: WorkDoorModel = {
  slug: technicalSlug,
  name: 'Техническая дверь',
  href: `${routes.projects}#${technicalSlug}`,
  price: { kind: 'from', amountSom: 30_000 },
  use: 'Для офисов, проходных и кассовых узлов',
  quoteLabel: 'Рассчитать техническую дверь',
  specs: [
    ['Металл снаружи', '1,8 мм'],
    ['Металл изнутри', '1,2 мм'],
    ['Покрытие', 'Полимерное с обеих сторон'],
    ['Цвет снаружи', 'По палитре RAL'],
    ['Замки', '«Гардиан», 2-й класс'],
  ],
  views: [
    {
      key: 'exterior',
      label: 'Снаружи',
      media: cover(technicalSlug, 'exterior', 'Наружная сторона графитовой технической двери с ручкой-скобой'),
      original: `${technicalFolder}/facade-front.webp`,
    },
    {
      key: 'interior',
      label: 'Изнутри',
      media: cover(technicalSlug, 'interior', 'Внутренняя сторона графитовой технической двери с нажимной ручкой'),
      original: `${technicalFolder}/inside-front.webp`,
    },
  ],
  photos: galleryPhotos(technicalFolder, [
    ['facade-front', 'Закрытая графитовая дверь с ручкой-скобой'],
    ['inside-front', 'Графитовая дверь с нажимной ручкой изнутри'],
    ['facade-open', 'Открытая графитовая дверь в проёме'],
    ['green-front', 'Зелёная металлическая дверь в проходной'],
    ['green-open', 'Открытая металлическая дверь с передаточным окном'],
    ['green-inside', 'Зелёная дверь с закрытым передаточным окном'],
    ['grey-angle', 'Серая техническая дверь, вид под углом'],
  ]),
  interiorPhotos: galleryPhotos(`${technicalFolder}/interior-examples`, [
    ['black-hall', 'Чёрная двустворчатая дверь с серебристой ручкой в проёме'],
    ['graphite-workshop', 'Фактурный графитовый металл и узкая створка технической двери'],
    ['paired-views', 'Два ракурса металлической двери с узкой створкой'],
    ['grey-entrance', 'Серая дверь с узкой створкой у ступеней'],
    ['grey-workshop', 'Серая техническая дверь с нажимной ручкой в мастерской'],
    ['brick-opening', 'Широкая двустворчатая дверь в кирпичном проёме'],
  ]),
};

const economySlug = 'economy';
const economyPlusSlug = 'economy-plus';
const economyFolder = `/doors/${economySlug}`;
const economyPlusFolder = `/doors/${economyPlusSlug}`;
const economyFinishes = [
  ['Лист металла', '1,5 мм'],
  ['Снаружи', 'Полимерное покрытие'],
  ['Изнутри', 'МДФ 6 мм, ламинация экошпоном (ПВХ)'],
] as const;

const economy: WorkDoorModel = {
  slug: economySlug,
  name: 'Эконом',
  href: `${routes.projects}#${economySlug}`,
  price: { kind: 'exact', amountSom: 23_000 },
  use: commonUse,
  quoteLabel: 'Рассчитать «Эконом»',
  specs: [
    ...economyFinishes,
    ['Замок', 'Kale 152, 1-й класс'],
    ['Дверная рама', 'Стандартная'],
    ['Макс. размер', '96 × 205 см'],
    ['Стены', 'Кирпич и бетон'],
  ],
  views: [
    {
      key: 'exterior',
      label: 'Снаружи',
      media: cover(economySlug, 'exterior', 'Серая металлическая дверь «Эконом» с чёрной ручкой справа'),
      original: `${economyFolder}/front-photo.webp`,
    },
    {
      key: 'interior',
      label: 'Изнутри',
      media: cover(economySlug, 'interior', 'Дверь «Эконом» изнутри со светло-серой фактурой дерева и чёрной ручкой слева'),
      original: `${economyFolder}/inside-photo.webp`,
      note: 'Визуализация по парному фото',
    },
  ],
  photos: galleryPhotos(economyFolder, [
    ['front-photo', 'Наружная сторона серой двери «Эконом»'],
    ['inside-photo', 'Внутренняя сторона той же двери со светлой древесной фактурой'],
    ['door-edge', 'Открытая дверь в выставочном зале, вид на торец'],
    ['wood-panel', 'Коричневая внутренняя панель под дерево'],
    ['dark-workshop', 'Металлическая дверь с тёмным полимерным покрытием'],
    ['landing', 'Установленная дверь на лестничной площадке'],
    ['light-inside', 'Дверь со светлой внутренней панелью'],
    ['brick-facade', 'Серая дверь на кирпичном фасаде'],
    ['handle-detail', 'Чёрная ручка и замок на панели под дерево'],
    ['white-panel', 'Белая внутренняя панель в тёмной раме'],
    ['dark-landing', 'Тёмная входная дверь в светлом проёме'],
    ['installed-front', 'Входная дверь частного дома снаружи'],
    ['installed-open', 'Та же дверь открыта, видна светлая внутренняя сторона'],
  ]),
};

const economyPlus: WorkDoorModel = {
  slug: economyPlusSlug,
  name: 'Эконом +',
  href: `${routes.projects}#${economyPlusSlug}`,
  price: { kind: 'exact', amountSom: 25_500 },
  use: commonUse,
  quoteLabel: 'Рассчитать «Эконом +»',
  specs: [
    ...economyFinishes,
    ['Замки', '«Гардиан», 2-й класс'],
    ['Полотно', 'Как у модели «Эконом»'],
    ['Дверная рама', 'Усиленная'],
    ['Макс. размер', '105 × 207 см'],
    ['Высота с фрамугой', 'До 260 см'],
    ['Стены', 'Кирпич, бетон, саман, газоблок и каркасные стены'],
  ],
  views: [
    {
      key: 'exterior',
      label: 'Снаружи',
      media: cover(economyPlusSlug, 'exterior', 'Бежевая стальная дверь «Эконом +» с металлической ручкой слева'),
      original: `${economyPlusFolder}/front-photo.webp`,
    },
    {
      key: 'interior',
      label: 'Изнутри',
      media: cover(economyPlusSlug, 'interior', 'Дверь «Эконом +» изнутри с гладкой светлой панелью в бежевой раме'),
      original: `${economyPlusFolder}/inside-photo.webp`,
      note: 'Визуализация по парному фото',
    },
  ],
  photos: galleryPhotos(economyPlusFolder, [
    ['front-photo', 'Бежевая стальная дверь на фасаде с сайдингом'],
    ['inside-photo', 'Светлая внутренняя панель той же двери в каркасном доме'],
    ['frame-house', 'Общий вид двери на фасаде каркасного дома'],
    ['brown-workshop', 'Коричневая металлическая дверь в мастерской'],
    ['dark-hall', 'Тёмная дверь в проёме'],
    ['installation', 'Тёмная входная дверь во время монтажа'],
    ['dark-facade', 'Чёрная дверь на светлом фасаде'],
    ['white-panel', 'Внутренняя панель с белыми прямоугольными филёнками'],
    ['green-panel', 'Зелёная дверь с прямоугольными филёнками'],
    ['graphite-workshop', 'Графитовая дверь с металлической ручкой'],
  ]),
};

export const workDoorModels = [model10, model5Mirrors, technicalDoor, economy, economyPlus];
