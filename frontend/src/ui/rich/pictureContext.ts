/**
 * @file pictureContext.ts
 * @description What the parts of the compose editor share about pictures in the text: the draft that holds them (a picture is an inline attachment of it) and `insertFiles`, which makes pictures of the pictures among some files and attachments of the rest. No draft (the editor of a saved reply) means no context, and no pictures.
 * Used by: ComposeEditor (provides it), ComposeToolbar (Insert picture), PictureElement (shows a picture).
 */
import { createContext, useContext } from 'react';

export interface PictureHost {
  draft: string;
  insertFiles: (files: File[]) => void;
  /** Where a picture's bytes come from when it is not an attachment of the draft (the signature editor holds its picture itself). */
  urlOf?: (cid: string) => Promise<string>;
}

export const PictureContext = createContext<PictureHost | null>(null);

export const usePictureHost = (): PictureHost | null => useContext(PictureContext);
