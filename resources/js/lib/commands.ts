import { router } from '@inertiajs/react';

import type { IconName } from '@/components/ui/Icon';
import { conversationHref } from '@/components/inboxes/ConversationPane';
import { meFirst, since } from '@/lib/format';

export interface Command {
    label: string;
    hint: string;
    run: () => void;
    detail?: string;
    icon?: IconName;
    tone?: string;
    /** Further choices shown under the command once it's picked; Enter runs the first. */
    choices?: { label: string; run: () => void }[];
}

export interface FoundItem {
    id: string;
    name: string;
    detail: string;
    inbox_id?: string;
    number?: number;
    assigned?: boolean;
}

/** What the workspace's command menu endpoint answers. */
export interface CommandMenu {
    unassigned: { ids: string[]; inbox: string; oldest: string } | null;
    unanswered: {
        id: string;
        inbox_id: string;
        number: number;
        subject: string;
        customer_name: string | null;
        customer_email: string;
        last_message_at: string;
    } | null;
    pending: { id: string; name: string }[] | null;
    sandbox: string[] | null;
    members: { id: string; name: string }[] | null;
    conversations: FoundItem[] | null;
    templates: FoundItem[] | null;
    contacts: FoundItem[] | null;
}

export async function loadCommandMenu(url: string, signal: AbortSignal): Promise<CommandMenu> {
    const response = await fetch(url, { headers: { Accept: 'application/json' }, signal });
    if (!response.ok) {
        throw new Error(`command menu: ${response.status}`);
    }
    return response.json();
}

export function matchingCommands(commands: Command[], words: string) {
    return commands.filter((command) => `${command.label} ${command.detail ?? ''}`.toLowerCase().includes(words));
}

export function buildSuggestions(menu: CommandMenu, { base, me }: { base: string; me: string }): Command[] {
    const commands: Command[] = [];
    const { unassigned, unanswered } = menu;

    if (unassigned) {
        const count = unassigned.ids.length;
        const them = count === 1 ? 'it' : count === 2 ? 'both' : `all ${count}`;
        const assign = (assignee_id: string) =>
            router.post(`${base}/conversation-batches`, { ids: unassigned.ids, assignee_id }, { preserveScroll: true });
        const members = meFirst(menu.members ?? [], me);
        commands.push({
            label:
                count === 1
                    ? `Assign the unassigned ${unassigned.inbox} conversation`
                    : `Assign the ${count} unassigned ${unassigned.inbox} conversations`,
            detail: `oldest waiting ${since(unassigned.oldest)}`,
            hint: 'Choose who',
            icon: 'person',
            tone: 'bg-(--section-inbox)',
            run: () => assign(me),
            choices: members.map((member) => ({
                label: member.id === me ? `Assign ${them} to me` : member.name,
                run: () => assign(member.id),
            })),
        });
    }
    if (unanswered) {
        commands.push({
            label: `#${unanswered.number} Reply to ${unanswered.customer_name ?? unanswered.customer_email}`,
            detail: `${unanswered.subject} · no reply for ${since(unanswered.last_message_at)}`,
            hint: 'Reply',
            icon: 'chat',
            tone: 'bg-(--section-inbox)',
            run: () => router.visit(conversationHref(base, unanswered)),
        });
    }
    for (const domain of menu.pending ?? []) {
        commands.push({
            label: `Check DNS for ${domain.name}`,
            detail: 'Pending · looks for its DNS records again, then AWS verifies the domain',
            hint: 'Check',
            icon: 'globe',
            tone: 'bg-(--section-senders)',
            run: () => router.post(`${base}/identities/${domain.id}/dns-checks`, {}, { preserveScroll: true }),
        });
    }
    for (const region of menu.sandbox ?? []) {
        commands.push({
            label: `Request production access in ${region}`,
            detail: 'Sandbox: verified recipients only, 200 a day · AWS reviews, usually within a day',
            hint: 'Request…',
            icon: 'shield',
            tone: 'bg-(--section-settings)',
            run: () => router.visit(`${base}/settings/aws?production=${region}`),
        });
    }

    return commands;
}

export function conversationCommand(item: FoundItem, base: string): Command {
    return {
        label: `#${item.number} ${item.name}`,
        detail: `${item.detail}${item.assigned ? '' : ' · Unassigned'}`,
        hint: 'Open',
        icon: 'chat',
        tone: 'bg-(--section-inbox)',
        run: () => router.visit(conversationHref(base, { id: item.id, inbox_id: item.inbox_id ?? '' })),
    };
}

export function templateCommand(item: FoundItem, base: string): Command {
    return {
        label: item.name,
        detail: item.detail,
        hint: 'Open',
        icon: 'templates',
        tone: 'bg-(--section-templates)',
        run: () => router.visit(`${base}/templates/${item.id}`),
    };
}

export function contactCommand(item: FoundItem, base: string): Command {
    const email = item.detail.split(' · ')[0];

    return {
        label: item.name,
        detail: `${item.detail} · their conversations`,
        hint: 'Open',
        icon: 'person',
        tone: 'bg-(--section-audience)',
        run: () => router.visit(`${base}/inboxes?${new URLSearchParams({ view: 'all', q: email })}`),
    };
}
