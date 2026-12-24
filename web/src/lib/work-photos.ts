export interface WorkPhoto {
  src: string;
  thumb: string;
  alt: string;
}

export function galleryPhotos(folder: string, files: readonly (readonly [string, string])[]): WorkPhoto[] {
  return files.map(([slug, alt]) => ({
    src: `${folder}/${slug}.webp`,
    thumb: `${folder}/${slug}-360.webp`,
    alt,
  }));
}
