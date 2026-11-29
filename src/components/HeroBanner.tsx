'use client';

import React, { useState } from 'react';
import { Play, Info, Star, Shuffle, Heart } from 'lucide-react';
import { MediaItem } from '@/types';
import { Button } from '@/components/ds';

interface HeroBannerProps {
  media: MediaItem | null;
  onPlay: (media: MediaItem) => void;
  onMoreInfo: (media: MediaItem) => void;
  onShuffle?: () => void;
  isLiked?: boolean;
  onToggleLike?: (media: MediaItem) => void;
}

const HERO_HEIGHT = 'h-[72vh] min-h-[520px] max-h-[820px]';
/** From `md` up the hero follows the 16:9 backdrop (56.25vw) so it is not cropped top and bottom, capped by the viewport. */
const HERO_HEIGHT_WIDE = 'md:h-[min(56.25vw,86vh)] md:min-h-[560px] md:max-h-[960px]';

/** Full-bleed featured title. Renders a skeleton while `media` is null. */
export const HeroBanner: React.FC<HeroBannerProps> = ({
  media,
  onPlay,
  onMoreInfo,
  onShuffle,
  isLiked = false,
  onToggleLike,
}) => {
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null);

  if (!media) {
    return (
      <div className={`relative w-full ${HERO_HEIGHT} ${HERO_HEIGHT_WIDE}`} aria-hidden="true">
        <div className="absolute inset-0 skeleton opacity-40" />
        <div className="absolute inset-0 bg-gradient-to-t from-[var(--background)] via-transparent to-transparent" />
        <div className="relative h-full max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 flex flex-col justify-end pb-16 gap-4">
          <div className="h-4 w-40 rounded skeleton" />
          <div className="h-12 w-[28rem] max-w-full rounded-lg skeleton" />
          <div className="h-4 w-[34rem] max-w-full rounded skeleton" />
          <div className="h-4 w-[24rem] max-w-full rounded skeleton" />
          <div className="flex gap-3 pt-3">
            <div className="h-12 w-32 rounded-full skeleton" />
            <div className="h-12 w-36 rounded-full skeleton" />
          </div>
        </div>
      </div>
    );
  }

  const year = (media.releaseDate || media.firstAirDate)?.split('-')[0];
  const imageReady = !media.backdropPath || loadedSrc === media.backdropPath;
  const meta = [
    media.mediaType === 'tv' ? 'Series' : 'Film',
    year,
    media.duration ? `${Math.floor(media.duration / 60) ? `${Math.floor(media.duration / 60)}h ` : ''}${media.duration % 60}m` : null,
    ...(media.genres || []).slice(0, 3),
  ].filter(Boolean);

  return (
    <div className={`relative w-full ${HERO_HEIGHT} ${HERO_HEIGHT_WIDE} overflow-hidden`}>
      {media.backdropPath && (
        <>
          {/* Ambient fill: a blurred copy of the backdrop covers the area the uncropped image leaves free */}
          <img
            src={media.backdropPath}
            alt=""
            aria-hidden="true"
            decoding="async"
            className={`hidden md:block absolute inset-0 w-full h-full object-cover scale-110 blur-2xl transition-opacity duration-[1200ms] ease-out ${
              imageReady ? 'opacity-45' : 'opacity-0'
            }`}
          />
          {/* Backdrop: cropped to cover on phones; on wider screens shown whole at 16:9, anchored right, fading into the ambient fill */}
          <img
            src={media.backdropPath}
            alt=""
            fetchPriority="high"
            decoding="async"
            onLoad={() => setLoadedSrc(media.backdropPath!)}
            className={`absolute inset-0 w-full h-full object-cover object-center md:left-auto md:w-auto md:max-w-none md:aspect-video md:[mask-image:linear-gradient(to_right,transparent,black_30%)] transition-all duration-[1200ms] ease-out ${
              imageReady ? 'opacity-100 scale-100' : 'opacity-0 scale-105'
            }`}
          />
        </>
      )}
      {/* Shading kept short so faces near the top and bottom edges stay visible: navbar scrim, bottom fade into the page, left fade behind the text */}
      <div className="pointer-events-none absolute inset-x-0 top-0 h-36 bg-gradient-to-b from-black/80 via-black/35 to-transparent" />
      <div className="absolute inset-x-0 bottom-0 h-2/5 md:h-1/4 bg-gradient-to-t from-[var(--background)] to-transparent" />
      <div className="absolute inset-0 bg-gradient-to-r from-[color-mix(in_srgb,var(--background)_92%,transparent)] via-[color-mix(in_srgb,var(--background)_45%,transparent)] to-transparent md:via-[color-mix(in_srgb,var(--background)_20%,transparent)] md:to-transparent md:to-60%" />
      <div className="md:hidden absolute inset-0 bg-gradient-to-t from-[var(--background)] via-[color-mix(in_srgb,var(--background)_35%,transparent)] to-transparent" />

      <div className="relative h-full max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 flex flex-col justify-end pt-28 md:pt-20 pb-14 sm:pb-16">
        <div className="max-w-xl space-y-4 animate-[hero-in_700ms_ease-out_both]">
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs sm:text-sm font-medium text-zinc-300">
            {media.voteAverage > 0 && (
              <span className="inline-flex items-center gap-1 text-white">
                <Star className="w-3.5 h-3.5 fill-amber-400 text-amber-400 shrink-0" />
                <span>{media.voteAverage.toFixed(1)}</span>
              </span>
            )}
            {meta.map((m, i) => (
              <React.Fragment key={`${m}-${i}`}>
                {(i > 0 || media.voteAverage > 0) && <span className="text-zinc-600">•</span>}
                <span>{m}</span>
              </React.Fragment>
            ))}
          </p>

          <h1 className="font-display text-4xl sm:text-6xl lg:text-7xl font-bold tracking-tight text-white leading-[0.95] text-balance drop-shadow-[0_4px_24px_rgba(0,0,0,0.5)]">
            {media.title}
          </h1>

          {media.overview && (
            <p className="text-zinc-300/90 text-sm sm:text-base leading-relaxed line-clamp-3 max-w-lg">{media.overview}</p>
          )}

          <div className="flex flex-wrap items-center gap-3 pt-2">
            <button
              type="button"
              onClick={() => onPlay(media)}
              className="h-11 px-6 rounded-full inline-flex items-center justify-center gap-2 bg-white text-black font-semibold text-sm sm:text-base leading-none shadow-xl shadow-black/30 hover:bg-zinc-200 active:scale-[0.97] transition-all"
            >
              <Play className="w-4 h-4 fill-current shrink-0" />
              <span className="text-trim">Play</span>
            </button>
            <button
              type="button"
              onClick={() => onMoreInfo(media)}
              className="h-11 px-6 rounded-full inline-flex items-center justify-center gap-2 bg-zinc-900/75 hover:bg-zinc-800/90 text-white font-semibold text-sm sm:text-base leading-none backdrop-blur-xl ring-1 ring-inset ring-white/15 hover:ring-white/25 active:scale-[0.97] transition-all"
            >
              <Info className="w-4 h-4 shrink-0" />
              <span className="text-trim">More info</span>
            </button>
            {onToggleLike && (
              <Button
                size="lg"
                className="ds-pill"
                pressed={Boolean(isLiked)}
                title={isLiked ? 'Remove from Liked' : 'Like this title (improves recommendations)'}
                aria-label="Like title"
                onPress={() => onToggleLike(media)}
              >
                <Heart className={`w-4 h-4 shrink-0 ${isLiked ? 'fill-rose-400 text-rose-400' : ''}`} />
              </Button>
            )}
            {onShuffle && (
              <button
                type="button"
                onClick={onShuffle}
                title="Surprise me with another recommendation"
                aria-label="Surprise me"
                className="h-11 px-5 rounded-full inline-flex items-center justify-center gap-2 bg-zinc-900/75 hover:bg-zinc-800/90 text-zinc-200 hover:text-white font-semibold text-sm sm:text-base leading-none backdrop-blur-xl ring-1 ring-inset ring-white/15 hover:ring-white/25 active:scale-[0.97] transition-all"
              >
                <Shuffle className="w-4 h-4 shrink-0" />
                <span className="text-trim">Surprise me</span>
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
