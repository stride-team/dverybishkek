import type { Media } from './types';

export interface StudioDoor {
  slug: string;
  name: string;
  tagline: string;
  cover: Media;
  coverInterior: Media | null;
}

function studioPhoto(slug: string, alt: string): Media {
  const base = `/doors/${slug}`;
  return {
    id: `studio-${slug}`,
    alt,
    width: 1120,
    height: 1400,
    color: '#fff',
    src: `${base}.jpg`,
    variants: [480, 800, 1120].map((width) => ({
      width,
      height: width * 5 / 4,
      format: 'webp',
      url: `${base}-${width}.webp`,
    })),
    frame: null,
    isDemo: false,
  };
}

/** The catalog pairs the same photographed doors with warm showroom lighting. */
export function catalogDoorPhoto(photo: Media): Media {
  const catalogPath = (url: string) => url.replace('/doors/', '/doors/catalog/');
  return {
    ...photo,
    id: `${photo.id}-catalog`,
    color: '#3b3631',
    src: catalogPath(photo.src),
    variants: photo.variants.map((variant) => ({ ...variant, url: catalogPath(variant.url) })),
  };
}

/** The same door with its showroom photos in place of the white studio shots. */
export function inShowroom(door: StudioDoor): StudioDoor {
  return {
    ...door,
    cover: catalogDoorPhoto(door.cover),
    coverInterior: door.coverInterior && catalogDoorPhoto(door.coverInterior),
  };
}

export const catalogCover: Media = {
  id: 'steel-doors-campaign',
  alt: 'Две стальные двери GAUS с остеклением в тёплом студийном свете',
  width: 1120,
  height: 1400,
  src: '/brand/steel-doors-campaign.jpg',
  variants: [520, 840, 1120].map((width) => ({
    width, height: width * 5 / 4, format: 'webp', url: `/brand/steel-doors-campaign-${width}.webp`,
  })),
  color: '#3b3631',
  frame: null,
  isDemo: false,
};

export const studioDoors: StudioDoor[] = [
  {
    slug: 'graphite-keypad',
    name: 'Графитовая дверь с кодовым замком',
    tagline: 'Фактурное полотно и узкая боковая створка',
    cover: studioPhoto('graphite-keypad', 'Графитовая стальная дверь с узкой створкой, кодовым замком и круглой ручкой'),
    coverInterior: null,
  },
  {
    slug: 'vertical-glass',
    name: 'Дверь с вертикальным стеклом',
    tagline: 'Тёмное полотно с узкой стеклянной вставкой',
    cover: studioPhoto('vertical-glass', 'Тёмная стальная дверь с вертикальной стеклянной вставкой и круглой ручкой'),
    coverInterior: studioPhoto('vertical-glass-inside', 'Другая сторона двери со стеклянной вставкой и верхним доводчиком'),
  },
  {
    slug: 'grey-sidelight',
    name: 'Серая дверь с боковыми окнами',
    tagline: 'Шесть прямоугольных секций и горизонтальные линии на полотне',
    cover: studioPhoto('grey-sidelight', 'Серая дверь с шестью прямоугольными секциями слева и круглой ручкой'),
    coverInterior: null,
  },
  {
    slug: 'transom',
    name: 'Дверь с остеклением сверху',
    tagline: 'Стеклянная фрамуга и изогнутая ручка',
    cover: studioPhoto('transom', 'Тёмная входная дверь со стеклянной фрамугой и изогнутой длинной ручкой'),
    coverInterior: null,
  },
  {
    slug: 'single-keypad',
    name: 'Одностворчатая дверь с кодовым замком',
    tagline: 'Гладкое тёмное полотно',
    cover: studioPhoto('single-keypad', 'Тёмная одностворчатая дверь с круглой ручкой и кодовым замком справа'),
    coverInterior: null,
  },
  {
    slug: 'grey-wide',
    name: 'Широкая серая дверь',
    tagline: 'Два полотна и центральная вставка',
    cover: studioPhoto('grey-wide', 'Широкая серая стальная дверь с двумя полотнами и узкой центральной вставкой'),
    coverInterior: null,
  },
  {
    slug: 'black-double',
    name: 'Двухстворчатая дверь',
    tagline: 'Тёмное полотно и круглая ручка',
    cover: studioPhoto('black-double', 'Тёмная двухстворчатая дверь с узкой левой створкой и круглой ручкой'),
    coverInterior: studioPhoto('black-double-inside', 'Другая сторона тёмной двери с верхним доводчиком'),
  },
];

/** Doors as the site shows them: catalog and homepage share the warm showroom photos. */
export const showroomDoors: StudioDoor[] = studioDoors.map(inShowroom);
