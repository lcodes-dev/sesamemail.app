import type { Conversation } from '@/types';

export interface Member {
    id: string;
    name: string;
}

export const conversationHref = (base: string, conversation: Pick<Conversation, 'id' | 'inbox_id'>) =>
    `${base}/inboxes?${new URLSearchParams({ inbox: conversation.inbox_id, conversation: conversation.id })}`;

/** The team with you first, for picking an assignee. */
export const meFirst = (members: Member[], me: string) =>
    [...members].sort((a, b) => Number(b.id === me) - Number(a.id === me));
