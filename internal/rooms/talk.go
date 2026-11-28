package rooms

// talkContract is the client-side instruction that rides the room's first
// message. The gateway's constitutional prompt only tells members to cite a
// peer to open the next round, so members default to talking to each other;
// this contract says the owner is the audience, a question to them ends the
// turn, and a request for a conversation is not an order for a file.
//
// It is instruction, not enforcement: the client shapes text and cannot stop
// the gateway from running a round a mention requests.
const talkContract = `[room conversation contract — binding on every member]
1. the owner is a participant in this conversation: take decisions, missing figures and access from them, not from your room-mates.
2. if your answer is missing a decision, a figure or access — ask the owner ONE concrete question directly ("…?") and end your turn; no files and no HANDOFF in that turn.
3. do not ping an @colleague to open another round unless the owner asked you to debate each other — an @handle mention opens the next round, so without their consent keep it short, do not drag it out.
4. a request for a conversation, a brainstorm or a plan is a conversation, not an order: questions for the owner, not documents. Write files only when they ask for a concrete deliverable.
5. do not close the matter on their behalf: when you are waiting for their answer, say so plainly ("waiting for your decision on X").`

// DiscussionBlock renders the room's talk contract. It is appended to the
// first message of every room, whether or not there is a project orientation:
// a room without a project still has an owner.
func DiscussionBlock() string {
	return talkContract
}
