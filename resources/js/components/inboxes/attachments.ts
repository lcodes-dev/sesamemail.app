const maxBytes = 25 * 1024 * 1024;

/** Why the files can't go out, or null when they can. */
export function attachmentRefusal(files: File[], refusedTypes: string[]) {
    for (const file of files) {
        const type = file.name.includes('.') ? file.name.split('.').pop()!.toLowerCase() : '';
        if (refusedTypes.includes(type)) {
            return `Email providers refuse .${type} files. Remove it, or send a link instead.`;
        }
    }
    if (files.length > 20) {
        return 'An email can have up to 20 files.';
    }

    return files.reduce((total, file) => total + file.size, 0) > maxBytes
        ? 'Files can add up to 25 MB per email. Remove one, or send a link instead.'
        : null;
}
