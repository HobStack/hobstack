package team

import (
	"fmt"
	"log"
	"strings"

	"hobstack/internal/orders"
	"hobstack/internal/prompt"
)

// orders.go: "push it" is a push, not a merge and a push. The order the user gave for a run's work goes with it: in words in
// the turn, and to the check of every command (prompt.Decision.Order), which refuses the git steps it left out.

// orderOf: the user's messages of the run, and on a task the chat request it comes from (its own or that of a task above it)
// with what the user said since when they sent it back.
func (t *Team) orderOf(taskID int64, asks []string) orders.Order {
	said := append([]string{}, asks...)
	for id, depth := taskID, 0; id != 0 && depth < 10; depth++ {
		task, err := t.st.GetTask(id)
		if err != nil {
			log.Printf("the order for task %d: %v", id, err)
			return orders.Order{}
		}
		if task.ByUser && task.Feedback != "" {
			said = append(said, task.Feedback)
		}
		req, err := t.chatRequest(id)
		if err != nil {
			log.Printf("the order for %s: %v", task.Ref(), err)
			return orders.Order{}
		}
		if req != "" {
			return orders.Read(append(said, req))
		}
		if task.ParentTaskID == nil {
			if taskID != 0 {
				return orders.Order{} // written on the board, a schedule...: its description says what to do
			}
			break
		}
		id = *task.ParentTaskID
	}
	return orders.Read(said)
}

func orderTurn(o orders.Order) string {
	if len(o.Unsaid) == 0 {
		return prompt.OrderLine
	}
	return prompt.OrderLine + fmt.Sprintf(" The user's order here, word for word: %q. It does not name, so do not do and do not hand on: %s.", o.Text, strings.Join(o.Unsaid, ", "))
}
