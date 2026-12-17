' Visual Basic .NET module
REM Legacy REM comment
Module Program
    Function Greet(ByVal name As String) As String
        Dim remove As Integer = 1
        Dim ok As Boolean = True
        If name Is Nothing Then
            Return "say ""hello"""
        End If
        Return name
    End Function
End Module
