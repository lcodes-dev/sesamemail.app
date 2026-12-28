import { useHttp } from '@inertiajs/react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Field from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import { RowAction } from '@/components/ui/primitives';
import Tabs from '@/components/ui/Tabs';
import { useWorkspace } from '@/lib/hooks';

interface Asset {
    id: string;
    filename: string;
    url: string;
}

export type ImageSize = 'small' | 'medium' | 'full';

export interface PickedImage {
    url: string;
    /** What it shows, in words. */
    alt: string;
    size: ImageSize;
}

export const imageTypes = 'image/png,image/jpeg,image/gif,image/webp';
const sizes = { small: 'Small', medium: 'Medium', full: 'Full width' };
const widths = { small: '27%', medium: '54%', full: '100%' };

/** The first image among files that were dropped or pasted. */
export const imageIn = (files: FileList) => [...files].find((file) => imageTypes.split(',').includes(file.type));

/** Uploads an image, or picks one from before. For an image in the text it also asks what it shows and how big. */
export default function ImagePicker({
    title = 'Add an image',
    action = 'Add image',
    start,
    file,
    logo = false,
    onPick,
    onClose,
}: {
    title?: string;
    action?: string;
    /** The image being changed. */
    start?: PickedImage;
    /** Dropped or pasted where the image goes, to upload at once. */
    file?: File;
    logo?: boolean;
    onPick: (image: PickedImage) => void;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const input = useRef<HTMLInputElement>(null);
    const listing = useHttp<Record<string, never>, Asset[]>({});
    const uploading = useHttp<{ image: File | null }, Asset>({ image: null });
    const deleting = useHttp<Record<string, never>>({});
    const [assets, setAssets] = useState<Asset[]>([]);
    const [image, setImage] = useState<PickedImage>(start ?? { url: '', alt: '', size: 'full' });
    const [dragging, setDragging] = useState(false);
    /** The image whose deletion was asked for once. */
    const [sure, setSure] = useState('');
    const [problem, setProblem] = useState('');
    const chosen = assets.find(({ url }) => url === image.url);

    const upload = (picked: File | undefined) => {
        if (!picked) {
            return;
        }
        setProblem('');
        if (picked.size > 5 * 1024 * 1024) {
            setProblem('Images can be up to 5 MB.');
            return;
        }
        uploading.transform(() => ({ image: picked }));
        uploading
            .post(`${base}/template-assets`, {
                onSuccess: (asset) => {
                    setAssets((before) => [asset, ...before.filter(({ id }) => id !== asset.id)]);
                    setImage((before) => ({ ...before, url: asset.url }));
                },
                onError: (errors) => setProblem(errors.image ?? 'It didn’t upload. Try again.'),
            })
            .catch(() => setProblem((before) => before || 'It didn’t upload. Try again.'));
    };
    const remove = (asset: Asset) =>
        deleting
            .delete(`${base}/template-assets/${asset.id}`, {
                onSuccess: () => {
                    setAssets((before) => before.filter(({ id }) => id !== asset.id));
                    setImage((before) => ({ ...before, url: '' }));
                },
            })
            .catch(() => setProblem('It wasn’t deleted. Try again.'));

    const open = useEffectEvent(() => {
        listing
            .get(`${base}/template-assets`, {
                onSuccess: (found) =>
                    setAssets((before) => [
                        ...before,
                        ...found.filter(({ id }) => !before.some((one) => one.id === id)),
                    ]),
            })
            .catch(() => undefined);
        upload(file);
    });
    useEffect(() => open(), []);

    return createPortal(
        <Dialog
            title={title}
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button
                        type="button"
                        disabled={image.url === '' || uploading.processing}
                        onClick={() => onPick({ ...image, alt: image.alt.trim() })}
                    >
                        {action}
                    </Button>
                </>
            }
        >
            <input
                ref={input}
                type="file"
                hidden
                accept={imageTypes}
                onChange={(event) => {
                    upload(event.target.files?.[0]);
                    event.target.value = '';
                }}
            />
            <button
                type="button"
                onClick={() => input.current?.click()}
                onDragOver={(event) => {
                    event.preventDefault();
                    setDragging(true);
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={(event) => {
                    event.preventDefault();
                    setDragging(false);
                    const dropped = imageIn(event.dataTransfer.files);
                    if (dropped) {
                        upload(dropped);
                    } else {
                        setProblem('Upload a PNG, JPEG, GIF or WebP image.');
                    }
                }}
                className={`flex h-24 cursor-pointer flex-col items-center justify-center gap-1 rounded-control border border-dashed bg-page text-ui text-ink hover:bg-fill ${dragging ? 'border-primary' : 'border-field'}`}
            >
                <Icon name="image" className="size-5 text-ink-muted" />
                <b className="font-semibold">
                    {uploading.processing ? 'Uploading…' : 'Drop an image here, or choose one'}
                </b>
                <span className="text-xs text-ink-muted">PNG, JPEG, GIF or WebP, up to 5 MB</span>
            </button>
            {problem && (
                <p role="alert" className="m-0 text-ui text-bad">
                    {problem}
                </p>
            )}
            {assets.length > 0 && (
                <div
                    role="radiogroup"
                    aria-label="Your images"
                    className="grid max-h-[152px] grid-cols-5 gap-2 overflow-y-auto"
                >
                    {assets.map((asset) => (
                        <button
                            key={asset.id}
                            type="button"
                            role="radio"
                            aria-checked={asset.url === image.url}
                            aria-label={asset.filename}
                            title={asset.filename}
                            onClick={() => setImage({ ...image, url: asset.url })}
                            className="grid h-[72px] cursor-pointer place-items-center overflow-hidden rounded-lg border-2 border-line bg-white p-1 aria-checked:border-primary"
                        >
                            <img src={asset.url} alt="" loading="lazy" className="max-h-full max-w-full" />
                        </button>
                    ))}
                </div>
            )}
            {chosen && (
                <div className="flex items-center gap-2 text-ui text-ink-muted">
                    <span className="min-w-0 truncate">
                        {sure === chosen.id ? 'Emails that use it, sent ones too, will show a gap.' : chosen.filename}
                    </span>
                    <RowAction
                        label={sure === chosen.id ? 'Yes, delete' : 'Delete'}
                        className="ml-auto flex-none text-xs"
                        onClick={() => (sure === chosen.id ? remove(chosen) : setSure(chosen.id))}
                    />
                </div>
            )}
            {image.url !== '' && !image.url.startsWith('https://') && (
                <p className="m-0 text-ui text-bad">
                    People won’t see it: {new URL(image.url).origin} isn’t a public https address.
                </p>
            )}
            {!logo && image.url !== '' && (
                <>
                    <div className="flex h-36 items-center overflow-hidden rounded-control border border-line bg-white p-2">
                        <img
                            src={image.url}
                            alt=""
                            style={{ width: widths[image.size] }}
                            className="max-h-full object-contain object-left"
                        />
                    </div>
                    <Tabs
                        fullWidth
                        options={sizes}
                        value={image.size}
                        onChange={(size) => setImage({ ...image, size })}
                    />
                    <Field
                        label="What it shows"
                        placeholder="Our new office"
                        value={image.alt}
                        onChange={(event) => setImage({ ...image, alt: event.target.value })}
                        hint="Read out loud, and shown while images are blocked."
                    />
                </>
            )}
        </Dialog>,
        document.body,
    );
}
