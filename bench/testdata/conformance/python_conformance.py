@dataclass
#^^^^^^^^^ tag
class User(BaseModel):
#     ^^^^ type
#     ^^^^ !function
    def load(self, x: typing.Optional) -> bool:
    #   ^^^^ function
    #                        ^^^^^^^^ type
    #                                     ^^^^ type
        msg = f"hi {x.name:.2f}"
        #     ^ string
        #                 ^^^^ escape
        quote = foo("""He said "hi"""", bar)
        #           ^^^^^^^^^^^^^^^^^^ string
        #                               ^^^ plain
        url = "https://example.com/a%2fb%3dc"
        #                           ^^^ string
        return True
        #      ^^^^ boolean
